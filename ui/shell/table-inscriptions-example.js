'use strict';
// The example only publishes editable text. Calculation takes place in the
// ordinary Table worker after the user selects this child definition.
(function(host){
  const functions = [
`function ORD_SCRIPT(items, index, last, length, previous, priorLength) {
  // Conservative tapscript candidate check. A witness alone cannot prove
  // that an input actually spent the parent output it declares.
  if (items === null || index === null || last === null || length === null) return null;
  const annex = items >= 2n && last === "50";
  if (index !== items - (annex ? 3n : 2n)) return false;
  const prefix = annex ? previous : last;
  const bytes = annex ? priorLength : length;
  if (prefix === null || bytes === null) return null;
  return (prefix.toLowerCase() === "c0" || prefix.toLowerCase() === "c1") && bytes >= 33n &&
    bytes <= 4129n && (bytes - 33n) % 32n === 0n;
}`,
`function ORD_INSTRUCTION(hex, pos) {
  // Hex offsets are character offsets while decoding a push.
  if (pos < 0 || pos + 2 > hex.length) return null;
  const op = Number("0x" + hex.slice(pos, pos + 2));
  if (!(op >= 0)) return null;
  pos += 2;
  let size = op <= 75 ? op : 0;
  if (op >= 76 && op <= 78) {
    const width = op === 76 ? 1 : op === 77 ? 2 : 4;
    if (pos + width * 2 > hex.length) return null;
    for (let i = width - 1; i >= 0; i--) {
      size = size * 256 + Number("0x" + hex.slice(pos + 2*i, pos + 2*i + 2));
    }
    pos += width * 2;
  }
  const end = pos + size * 2;
  return end <= hex.length ? [op, pos, end] : null;
}`,
`function ORD_PUSH(hex, instruction) {
  if (instruction === null) return null;
  const op = instruction.at(0);
  if (op <= 78) return hex.slice(instruction.at(1), instruction.at(2)).toLowerCase();
  if (op === 79) return "81";
  return op >= 81 && op <= 96 ? (op-80).toString(16).padStart(2,"0") : null;
}`,
`function ORD_SCAN(hex, wanted) {
  "use bytes";
  // -1 counts complete envelopes. Otherwise return one record in script order.
  if (hex === null || wanted === null || hex.length % 2) return null;
  let pos = 0, state = 0, count = 0n, start = 0, stutter = false;
  let tag = null, pairs = [], numbers = [], seen = [], flags = [], chunks = [];
  let body = false, bodyStart = 0, tagsStart = 0, tagsEnd = 0;
  let pairsSize = 0, numbersSize = 0, byteTags = 0n;
  while (pos < hex.length) {
    const offset = pos / 2;
    const instruction = ORD_INSTRUCTION(hex, pos);
    // ord drops a malformed script in its entirety. Missing witness data
    // is handled separately above so it cannot look like zero matches.
    if (instruction === null) return wanted === -1n ? 0n : null;
    const op = instruction.at(0), at = instruction.at(1);
    pos = instruction.at(2);
    const push = op <= 78, size = (pos - at) / 2;
    if (state === 1 && op === 99) { state = 2; continue; }
    if (state === 2 && push && size === 3 && hex.slice(at,pos).toLowerCase() === "6f7264") {
      state = 3;
      tag = null; pairs = []; numbers = []; seen = []; flags = []; chunks = [];
      body = false; tagsStart = pos; pairsSize = 0; numbersSize = 0; byteTags = 0n;
      if (stutter) flags.push("stutter");
      continue;
    }
    if (state !== 3) {
      // A successful envelope leaves the last failed candidate's stutter
      // state in place. Only another failed candidate changes it.
      if (state !== 0) stutter = push && size === 0;
      state = push && size === 0 ? 1 : 0;
      if (state === 1) start = offset;
      continue;
    }
    if (op === 104) {
      if (count === wanted) {
        if (tag !== null) {
          flags.push("incomplete");
          pairsSize += tag.length + 3;
          if (pairsSize <= 130560) pairs.push(tag + ":?");
        }
        const bytes = chunks.join("");
        // Keep the common record within Table's text limit. Larger collections
        // use their original tag script bytes, without copying the witness.
        const large = pairsSize + numbersSize > 130560;
        if (large) flags.push("large-tags");
        return [start,pos/2,body ? bodyStart : "-",body ? bytes.length/2 : "-",
          body ? SHA256(bytes) : "-",flags.join(","),numbersSize <= 130560 ? numbers.join(",") : "-",
          large ? "-|" + tagsStart + "|" + (body ? tagsEnd : offset * 2) : pairs.join(",")].join("|");
      }
      count++; state = 0; continue;
    }
    const numeric = op === 79 || (op >= 81 && op <= 96);
    if (!push && !numeric) { state = 0; stutter = false; continue; }
    if (wanted !== count) continue;
    if (numeric && !flags.includes("pushnum")) flags.push("pushnum");
    const value = ORD_PUSH(hex, instruction);
    if (body) { if (value.length) chunks.push(value); continue; }
    if (tag === null) {
      if (value === "") { body = true; bodyStart = pos / 2; tagsEnd = offset * 2; }
      else {
        tag = value;
        // Keep exact tag bytes even for non-standard arbitrary-width keys.
        let number = 0n;
        if (tag.length <= 16) {
          for (let j = tag.length - 2; j >= 0; j -= 2) {
            number = number * 256n + BigInt("0x" + tag.slice(j, j + 2));
          }
        }
        const label = tag.length <= 16 ? String(number) : "hex:" + tag;
        numbersSize += label.length + 1;
        if (numbersSize <= 130560) numbers.push(label);
      }
      continue;
    }
    pairsSize += tag.length + value.length + 2;
    if (pairsSize <= 130560) pairs.push(tag + ":" + value);
    const mask = tag.length === 2 ? 1n << BigInt("0x" + tag) : 0n;
    const duplicate = mask ? (byteTags & mask) !== 0n : seen.includes(tag);
    if (duplicate && !flags.includes("duplicate")) flags.push("duplicate");
    if (mask) byteTags |= mask;
    else if (!duplicate) seen.push(tag);
    // ord consumes only the first pointer. A repeated pointer remains an
    // unrecognized even field. Tags 15 and 255 are recognized no-ops.
    if (tag === "42") {
      if (!flags.includes("unbound")) flags.push("unbound");
    } else if ((tag === "02" && duplicate) || !["01","02","03","05","07","09","0b","0d","0f","11","13","ff"].includes(tag)) {
      const flag = Number("0x" + tag.slice(0,2)) % 2 === 0 ? "unknown-even" : "unknown-odd";
      if (!flags.includes(flag)) flags.push(flag);
    }
    tag = null;
  }
  return wanted === -1n ? count : null;
}`,
`function ORD_PART(record, n) {
  if (record === null) return null;
  let start = 0;
  for (let i = 0n; i < n; i++) {
    start = record.indexOf("|", start) + 1;
    if (start === 0) return null;
  }
  const end = record.indexOf("|", start);
  const part = record.slice(start, end < 0 ? record.length : end);
  return part === "-" ? null : part;
}`,
`function ORD_LARGE_TAGS(hex, record) {
  "use bytes";
  if (hex === null || record === null) return null;
  const start = ORD_PART(record, 8n), end = ORD_PART(record, 9n);
  if (start === null || end === null) return null;
  return hex.slice(Number(start), Number(end)).toLowerCase();
}`,
`function ORD_UINT(hex, width) {
  "use bytes";
  if (hex === null || hex.length % 2 || width === null || width < 1n || width > 16n) return null;
  let value = 0n;
  // The pointer may be padded with zero bytes past its 64-bit value.
  for (let j = hex.length - 2; j >= 0; j -= 2) {
    const byte = Number("0x" + hex.slice(j, j + 2));
    if (!(byte >= 0) || (j >= Number(width) * 2 && byte !== 0)) return null;
    value = value * 256n + BigInt(byte);
  }
  return value;
}`,
`function ORD_ID(hex) {
  "use bytes";
  if (hex === null || hex.length < 64 || hex.length > 72 || hex.length % 2) return null;
  // A four-byte index can be padded. Shorter forms must be minimal.
  if (hex.length > 64 && hex.length < 72 && hex.endsWith("00")) return null;
  return REVERSE_BYTES(hex.slice(0,64)) + "i" + ORD_UINT(hex.slice(64), 4n);
}`,
`function ORD_TAG(pairs, tag, mode, raw = null, parent = null) {
  "use bytes";
  // 0 takes the first, 1 joins chunks, 2 lists declared parent IDs in
  // order, 3 counts valid IDs. A parent claim still needs a matching spend.
  if (pairs === null && raw === null) return null;
  let start = 0, values = [], count = 0n, chars = 0;
  while (start < (pairs === null ? raw.length : pairs.length)) {
    let key, value;
    if (pairs === null) {
      const first = ORD_INSTRUCTION(raw, start);
      if (first === null || first.at(2) === raw.length) break;
      const second = ORD_INSTRUCTION(raw, first.at(2));
      if (second === null) break;
      key = ORD_PUSH(raw, first);
      value = ORD_PUSH(raw, second);
      start = second.at(2);
    } else {
      const colon = pairs.indexOf(":", start);
      if (colon < 0) return null;
      let end = pairs.indexOf(",", colon);
      if (end < 0) end = pairs.length;
      key = pairs.slice(start, colon);
      value = pairs.slice(colon + 1, end);
      start = end + 1;
    }
    if (key !== tag || value === "?") continue;
    if (mode === 0n) return value;
    if (mode === 1n) values.push(value);
    else {
      const id = ORD_ID(value);
      if (id === null) continue;
      if (parent === count) return id;
      count++;
      if (parent !== null || mode === 3n) continue;
      chars += id.length + (values.length ? 1 : 0);
      if (chars > 131072) return null;
      values.push(id);
    }
  }
  if (mode === 3n) return count;
  return values.length ? values.join(mode === 1n ? "" : ",") : null;
}`,
`function ORD_RUNE(hex) {
  "use bytes";
  // A rune commitment names a rune. This alone does not establish an etching.
  if (hex === null || hex.length > 32) return null;
  const number = ORD_UINT(hex, 16n);
  if (number === null) return null;
  let next = number + 1n, name = "";
  while (next > 0n) {
    name = "ABCDEFGHIJKLMNOPQRSTUVWXYZ".at(Number((next - 1n) % 26n)) + name;
    next = (next - 1n) / 26n;
  }
  return name;
}`,
`function ORD_BODY(hex, start, end) {
  "use bytes";
  // Opt in with Body hex = ORD_BODY(data, [Body pushes offset], [End exclusive]).
  // Reassemble the stored content without decoding or following delegates.
  if (hex === null || start === null || end === null || start < 0n ||
      end <= start || end > BigInt(hex.length / 2)) return null;
  const stop = Number(end - 1n) * 2;
  if (hex.slice(stop,stop+2) !== "68") return null;
  const chunks = [];
  let pos = Number(start) * 2;
  while (pos < stop) {
    const instruction = ORD_INSTRUCTION(hex, pos);
    if (instruction === null || instruction.at(2) > stop) return null;
    const value = ORD_PUSH(hex, instruction);
    if (value === null) return null;
    if (value.length) chunks.push(value);
    pos = instruction.at(2);
  }
  return chunks.join("");
}`,
`function ORD_FLAG(flags, name) {
  return flags === null ? null : ("," + flags + ",").includes("," + name + ",");
}`,
`function ORD_MEDIA(hex) {
  "use bytes";
  // Decode UTF-8 strictly. The original hex remains available for invalid text.
  if (hex === null || hex.length % 2) return null;
  let text = "", part = "", i = 0;
  while (i < hex.length) {
    const first = Number("0x" + hex.slice(i, i + 2));
    i += 2;
    const count = first < 128 ? 0 : first >= 194 && first <= 223 ? 1 :
      first >= 224 && first <= 239 ? 2 : first >= 240 && first <= 244 ? 3 : -1;
    if (count < 0 || i + count * 2 > hex.length) return null;
    let code = count ? first & (63 >> count) : first;
    for (let n = 0; n < count; n++) {
      const byte = Number("0x" + hex.slice(i, i + 2));
      if (!(byte >= 128 && byte < 192)) return null;
      code = code * 64 + (byte & 63);
      i += 2;
    }
    // The worker string bridge would silently truncate an embedded NUL.
    if (code === 0 || (count === 2 && code < 2048) || (count === 3 && code < 65536) ||
        (code >= 55296 && code <= 57343) || code > 1114111) return null;
    part += String.fromCodePoint(code);
    if (part.length >= 1024) { text += part; part = ""; }
    if (text.length + part.length > 131072) return null;
  }
  return text + part;
}`
  ];
  host.GatewayInscriptionsExample = {
    name:'Inscriptions', parent:'witnesses',
    count:'IF(parent_tx.coinbase, 0, IF(ORD_SCRIPT(item_count, item_index, last_item_prefix, last_item_length, penultimate_item_prefix, penultimate_item_length), ORD_SCAN(data, -1), 0))',
    fields:[
      'Inscription ID = IF(IS_UNKNOWN(transaction_ordinal), null, CONCAT(parent_tx.txid, "i", transaction_ordinal))',
      'Content type = ORD_MEDIA([Content type hex])',
      'Body bytes = VALUE(ORD_PART([Envelope record], 3))',
      'Body SHA256 = ORD_PART([Envelope record], 4)',
      'Script offset = VALUE(ORD_PART([Envelope record], 0))',
      'Block height = parent_block.height',
      'Transaction number = parent_tx.tx_index',
      'Reveal transaction = parent_tx.txid',
      'Input number = input_index',
      'Witness item = item_index',
      'Envelope number = occurrence',
      'Transaction ordinal = transaction_ordinal',
      'End exclusive = VALUE(ORD_PART([Envelope record], 1))',
      'Block offset = data_offset + [Script offset]',
      'Has body = NOT(IS_UNKNOWN([Body bytes]))',
      'Body pushes offset = VALUE(ORD_PART([Envelope record], 2))',
      'Content type hex = ORD_TAG([Tag pairs hex], "01", 0, [Overflow tags hex])',
      'Metadata hex = ORD_TAG([Tag pairs hex], "05", 1, [Overflow tags hex])',
      'Tag numbers = ORD_PART([Envelope record], 6)',
      'Tag pairs hex = ORD_PART([Envelope record], 7)',
      'Parsing flags = ORD_PART([Envelope record], 5)',
      'Envelope record = ORD_SCAN(data, occurrence)',
      'Pointer = ORD_UINT([Pointer hex], 8)',
      'Parent IDs = ORD_TAG([Tag pairs hex], "03", 2, [Overflow tags hex])',
      'Parent count = ORD_TAG([Tag pairs hex], "03", 3, [Overflow tags hex])',
      'Metaprotocol = ORD_MEDIA([Metaprotocol hex])',
      'Content encoding = ORD_MEDIA([Content encoding hex])',
      'Delegate = ORD_ID([Delegate hex])',
      'Rune = ORD_RUNE([Rune hex])',
      'Properties hex = ORD_TAG([Tag pairs hex], "11", 1, [Overflow tags hex])',
      'Property encoding = ORD_MEDIA([Property encoding hex])',
      'Pointer hex = ORD_TAG([Tag pairs hex], "02", 0, [Overflow tags hex])',
      'Metaprotocol hex = ORD_TAG([Tag pairs hex], "07", 0, [Overflow tags hex])',
      'Content encoding hex = ORD_TAG([Tag pairs hex], "09", 0, [Overflow tags hex])',
      'Delegate hex = ORD_TAG([Tag pairs hex], "0b", 0, [Overflow tags hex])',
      'Rune hex = ORD_TAG([Tag pairs hex], "0d", 0, [Overflow tags hex])',
      'Property encoding hex = ORD_TAG([Tag pairs hex], "13", 0, [Overflow tags hex])',
      'Tag 15 hex = ORD_TAG([Tag pairs hex], "0f", 0, [Overflow tags hex])',
      'Tag 66 hex = ORD_TAG([Tag pairs hex], "42", 0, [Overflow tags hex])',
      'Tag 255 hex = ORD_TAG([Tag pairs hex], "ff", 0, [Overflow tags hex])',
      'Unbound by tags = OR(ORD_FLAG([Parsing flags], "unbound"), ORD_FLAG([Parsing flags], "unknown-even"))',
      'Duplicate field = ORD_FLAG([Parsing flags], "duplicate")',
      'Incomplete field = ORD_FLAG([Parsing flags], "incomplete")',
      'Pushnum = ORD_FLAG([Parsing flags], "pushnum")',
      'Stutter = ORD_FLAG([Parsing flags], "stutter")',
      'Overflow tags hex = ORD_LARGE_TAGS(data, [Envelope record])'
    ], functions
  };
})(globalThis);
