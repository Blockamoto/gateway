'use strict';
// Pure, in-memory reference for Table's ordered inputs and keyed outputs.
// The host supplies complete verified Table rows and the selected chain anchor.
// No network, durable storage or user JavaScript is executed by this module.
(function(host) {
  const format = 'gateway.table-state/1';
  const zero = '0'.repeat(64);
  const maxMoney = 2100000000000000n;
  function requireThat(ok, message) {
    if (!ok) throw new Error(message);
  }
  const hash = value => typeof value === 'string' && /^[a-f0-9]{64}$/.test(value);
  const index = n => Number.isSafeInteger(n) && n >= 0 && n <= 0xffffffff;
  const equal = (a, b) => !!a && !!b && a.height === b.height && a.block_hash === b.block_hash &&
    (!Object.hasOwn(b,'recipe_revision') || a.recipe_revision === b.recipe_revision);
  const position = row => [row.height, row.tx_index, row.output_index];
  const clone = value => JSON.parse(JSON.stringify(value));
  const serialized = value => typeof value === 'bigint' ? value.toString() : value;
  function amount(value) {
    requireThat((typeof value === 'string' && /^(0|[1-9]\d{0,15})$/.test(value)) ||
      (Number.isSafeInteger(value) && value >= 0) || typeof value === 'bigint', 'Missing or inexact amount');
    const n = BigInt(value);
    requireThat(n >= 0n && n <= maxMoney, 'Amount outside Bitcoin money range');
    return n;
  }
  function key(parts) {
    requireThat(Array.isArray(parts) && parts.length && parts.every(v =>
      index(v) || (typeof v === 'string' && v.length > 0 && v.length <= 256)), 'Incomplete state key');
    return JSON.stringify(parts);
  }
  const fields = (row, names) => names.map(n => Object.hasOwn(row,n) ? row[n] : null);
  function flag(row, name) {
    requireThat(Object.hasOwn(row, name) && typeof row[name] === 'boolean', 'Expected a Boolean field for ' + name);
    return row[name];
  }

  // Record only touched keys. A failed block, including a failed last row, leaves
  // no partial events or membership changes. Undo uses the same reverse log.
  function reverse(log) {
    for (let i = log.length - 1; i >= 0; --i) {
      const [map, k, prior] = log[i];
      if (prior === undefined) map.delete(k);
      else map.set(k, prior);
    }
  }
  function writer(log,firstOnly=false) {
    // Current-only rules need at most the value before this block. A live
    // row created and spent here must never leak into a saved undo entry.
    const seen=firstOnly?new Map():null;
    return (map, k, row) => {
      if(seen&&!seen.has(map))seen.set(map,new Set());
      if(!seen?.get(map).has(k))log.push([map, k, map.get(k)]);
      seen?.get(map).add(k);
      if (row === undefined) map.delete(k);
      else map.set(k, row);
    };
  }

  // The template, payload boundaries, network prefix and encoding choice live
  // in the recipe. All matching is on complete byte strings, never substrings.
  function base58(body, checksum) {
    const alphabet = '123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz';
    let n = BigInt('0x' + body + checksum), text = '';
    while (n > 0n) {
      text = alphabet[Number(n % 58n)] + text;
      n /= 58n;
    }
    return '1'.repeat((body + checksum).match(/^(?:00)*/)[0].length / 2) + text;
  }
  function bech32(hrp, version, payload, constant) {
    const alphabet = 'qpzry9x8gf2tvdw0s3jn54khce6mua7l';
    const generators = [0x3b6a57b2,0x26508e6d,0x1ea119fa,0x3d4233dd,0x2a1462b3];
    const words = [version];
    let acc = 0, bits = 0;
    for (let i = 0; i < payload.length; i += 2) {
      acc = (acc << 8) | parseInt(payload.slice(i,i+2),16);
      bits += 8;
      while (bits >= 5) {
        bits -= 5;
        words.push((acc >>> bits) & 31);
      }
    }
    if (bits) words.push((acc << (5 - bits)) & 31);
    const prefix = [...hrp].map(c => c.charCodeAt(0));
    let check = 1;
    for (const x of [...prefix.map(x=>x>>5),0,...prefix.map(x=>x&31),...words,0,0,0,0,0,0]) {
      const top = check >>> 25;
      check = ((check & 0x1ffffff) << 5) ^ x;
      for (let i = 0; i < 5; ++i) if ((top >>> i) & 1) check ^= generators[i];
    }
    check ^= constant;
    for (let bits = 25; bits >= 0; bits -= 5) words.push((check >>> bits) & 31);
    return hrp + '1' + words.map(w=>alphabet[w]).join('');
  }
  function secPoint(payload) {
    if (!/^(?:0[23][a-f0-9]{64}|04[a-f0-9]{128})$/.test(payload)) return null;
    const p = (1n << 256n) - (1n << 32n) - 977n;
    const x = BigInt('0x' + payload.slice(2,66));
    if (x >= p) return null;
    const rhs = (x * x * x + 7n) % p;
    let y = 1n;
    if (payload.length === 130) y = BigInt('0x' + payload.slice(66));
    else {
      let power = rhs;
      for (let n = (p + 1n) >> 2n; n; n >>= 1n) {
        if (n & 1n) y = (y * power) % p;
        power = (power * power) % p;
      }
    }
    return y < p && (y * y) % p === rhs ? payload : null;
  }
  function classifier(templates) {
    if (templates === undefined) return null;
    requireThat(Array.isArray(templates) && templates.length > 0 && templates.length <= 32, 'Invalid template list');
    const valid = s => typeof s === 'string' && /^(?:[a-f0-9]{2}){0,64}$/.test(s);
    for (const t of templates) {
      requireThat(valid(t.prefix) && valid(t.suffix) && index(t.length) && t.length > 0 && t.length <= 65 &&
        typeof t.kind === 'string' && t.kind.length <= 64, 'Invalid byte template');
      switch (t.encoding) {
        case 'sec': break;
        case 'base58check':
          requireThat(index(t.version) && t.version <= 255, 'Invalid version byte');
          break;
        case 'bech32': case 'bech32m':
          requireThat(index(t.version) && t.version <= 31 && typeof t.hrp === 'string' && /^[a-z0-9]{1,16}$/.test(t.hrp)
            && t.hrp.length + 8 + Math.ceil(t.length * 8 / 5) <= 90, 'Invalid encoding parameters');
          break;
        default: throw new Error('Unknown template encoding');
      }
    }
    const checksum = host.GatewayExpressions.compile({columns:{},formulas:[
      {scope:'outputs',source:'checksum = LEFT(HASH256(payload), 8)'}
    ]});
    return bytes => {
      for (const {kind,prefix,suffix,length,encoding,version,hrp} of templates) {
        if (bytes.length !== prefix.length + suffix.length + length * 2 ||
            !bytes.startsWith(prefix) || !bytes.endsWith(suffix)) continue;
        const body = bytes.slice(prefix.length,prefix.length + length * 2);
        let destination;
        if (encoding === 'base58check') {
          const payload = version.toString(16).padStart(2,'0') + body;
          destination = base58(payload,checksum.evaluate('outputs',{payload}).checksum);
        } else if (encoding === 'sec') destination = secPoint(body);
        else destination = bech32(hrp, version, body, encoding === 'bech32' ? 1 : 0x2bc830a3);
        return {kind,destination};
      }
      return {kind:null,destination:null};
    };
  }

  const maxCount = (1n << 64n) - 1n;
  function exact(value, signed = false) {
    requireThat((typeof value === 'string' && value.length <= 21 && /^(0|-?[1-9]\d*)$/.test(value)) ||
      Number.isSafeInteger(value) || typeof value === 'bigint', 'Missing or inexact count');
    const n = BigInt(value);
    requireThat(signed ? n >= -(1n<<63n) && n < (1n<<63n) : n >= 0n && n <= maxCount, 'Counter outside 64-bit range');
    return n;
  }
  function order(rule) {
    requireThat([rule.input_order,rule.output_order].every(x=>['forward','reverse'].includes(x)) &&
      ['head','tail'].includes(rule.reserve), 'Invalid source, destination or remainder order');
  }
  function validateRule(rule) {
    order(rule);
    if (rule.settlement) {
      declaration(rule.settlement,'input_order output_order reserve');
      order(rule.settlement);
    }
    requireThat(['issued-first','issued-last'].includes(rule.combine) &&
      typeof rule.unclaimed === 'string' && rule.unclaimed.length > 0 && rule.unclaimed.length <= 64 &&
      rule.unclaimed !== 'unspent', 'Invalid allocation rule');
  }

  // A general splitter for ordered streams. Spans may be sparse. Count every
  // unit when assigning destinations, but emit only the span intersections.
  // Reserve surplus BEFORE reversing input units. Surplus stays in source order.
  function *partition(total, sizes, spans, rule) {
    const paid = sizes.reduce((n,x)=>n+x,0n);
    requireThat(paid <= total, 'Requested allocation exceeds available units');
    let end = 0n;
    for (const item of spans) {
      requireThat(item.at >= end && item.length > 0n && item.at+item.length <= total, 'Invalid or overlapping source ranges');
      end = item.at + item.length;
    }
    if (!spans.length) return;
    function *intersect(destination, low, size, step) {
      if (!size) return;
      const high = low+size;
      let lo = 0, hi = spans.length;
      while (lo < hi) {
        const mid = (lo+hi) >>> 1;
        const item = spans[mid];
        if (step === 1 ? item.at+item.length <= low : item.at < high) lo = mid+1;
        else hi = mid;
      }
      for (let index = step === 1 ? lo : lo-1; index >= 0 && index < spans.length; index+=step) {
        const span = spans[index];
        if (span.at >= high || span.at+span.length <= low) break;
        const a = span.at > low ? span.at : low;
        const b = span.at+span.length < high ? span.at+span.length : high;
        const delta = (step === 1 ? a : b-1n) - span.at;
        yield {index,span,delta,destination,offset:step === 1 ? a-low : high-b,length:b-a,step};
      }
    }
    const base = rule.reserve === 'head' ? total-paid : 0n;
    const forward = rule.input_order === 'forward';
    let used = 0n;
    for (const [destination,size] of sizes.entries()) {
      const pos = rule.output_order === 'forward' ? used : paid-used-size;
      yield* intersect(destination,base + (forward ? pos : paid-pos-size),size,forward ? 1 : -1);
      used+=size;
    }
    yield* intersect(null, rule.reserve === 'head' ? 0n : paid,total-paid,1);
  }

  function distribute(count, capacities, rule, selected) {
    order(rule);
    requireThat(Array.isArray(capacities) && capacities.length > 0 && capacities.length <= 32,'Choose 1 to 32 capacities');
    const total = exact(count);
    const sizes = capacities.map(n=>exact(n));
    exact(sizes.reduce((n,x)=>n+x,0n));
    let remaining = total;
    for (let i=0; i<sizes.length; i++) {
      const k = rule.output_order === 'forward' ? i : sizes.length-1-i;
      if (sizes[k]>remaining) sizes[k]=remaining;
      remaining-=sizes[k];
    }
    const spans = selected === undefined ? (total ? [{at:0n,length:total}] : []) :
      selected.map(({offset,length})=>({at:exact(offset),length:exact(length)}));
    return [...partition(total,sizes,spans,rule)].map(({index,delta,destination,offset,length,step})=>({
      event:destination === null ? 'remainder' : 'allocation', total:total.toString(),
      ...(destination===null ? {} : {destination}), ...(selected ? {span_index:index} : {}),
      source_offset:delta.toString(),offset:offset.toString(),length:length.toString(),source_step:step
    }));
  }

  const outpoint = row => row.txid+':'+row.output_index;
  const outIdentity = row => ({height:row.height,block_hash:row.block_hash,txid:row.txid,
    tx_index:row.tx_index,output_index:row.output_index});
  const firstUnit = p => BigInt(p.start) + (p.stride === -1 ? BigInt(p.length)-1n : 0n);
  const unitOffset = (p,n) => BigInt(p.offset)+(n-firstUnit(p))*BigInt(p.stride || 1);
  const unitNumber = (p,offset) => firstUnit(p)+(offset-BigInt(p.offset))*BigInt(p.stride || 1);
  function orderedTransactions(list, rule) {
    const collectors = list.filter(tx => flag(tx.shared,rule.collector));
    requireThat(collectors.length === 1, 'Expected exactly one collector');
    return list.filter(tx => tx !== collectors[0]).concat(collectors);
  }

  // One collector receives the new units and all other transactions' remainders.
  // Order, quantity, issue, retention and terminal labels are recipe decisions.
  function allocator(rule, maps, byOutput, parent, tip, put) {
    const first = amount(tip?.next_unit ?? rule.first);
    const issued = amount(parent[rule.issue]);
    requireThat(first + issued <= maxMoney, 'Issued units outside money range');
    const mint = issued === 0n ? [] : [{first,length:issued,stride:1,source_offset:0n,source_step:1}];
    const fees = [];
    let lost = BigInt(tip?.lost ?? 0);
    function movement(entry,part,record) {
      if (!maps.movements) return;
      const event = !record ? 'lost' : !part.source ? 'issuance' :
        entry.tx_index === 0 ? 'fee_to_coinbase' : 'output_to_output';
      const k = key([entry.height,entry.tx_index,entry.output_index ?? 'lost',entry.range_index]);
      put(maps.movements,k,{...entry,event,outpoint:record?outpoint(entry):null,
        ...part.source,source_offset:part.source_offset.toString(),source_step:part.source_step});
    }
    const remember = (row, parts, status, startOffset, record) => {
      let offset = startOffset;
      const saved = [];
      for (const [range_index, part] of parts.entries()) {
        const start = (part.stride === 1 ? part.first : part.first-part.length+1n).toString();
        const entry = {...row,range_index,start,length:part.length.toString(),offset:offset.toString(),stride:part.stride};
        const location = {...entry,status};
        const k = key([start]);
        requireThat(!maps.locations.has(k), 'Conflicting interval start');
        put(maps.locations,k,location);
        movement(location,part,record);
        if (status !== 'unspent') put(maps.losses,k,location);
        if (record) {
          saved.push(entry);
          put(maps.ranges,key([...position(row),range_index]),entry);
        }
        offset+=part.length;
      }
      if (record) put(byOutput,key(position(row)),saved);
      return offset;
    };
    function remove(row, input, replaced) {
      const id = key(position(row));
      const parts = byOutput.get(id);
      requireThat(parts, 'Missing funding intervals');
      const result = [];
      for (const part of parts) {
        const k = key([part.start]);
        const prior = maps.locations.get(k);
        requireThat(prior?.status === 'unspent', 'Missing or spent funding interval');
        if (replaced) {
          const entry = {...part,status:rule.replaced,replaced_by:replaced};
          put(maps.locations,k,entry);
          put(maps.losses,k,entry);
          if (maps.movements) {
            const ref = key([...position(row),part.range_index]);
            put(maps.movements,ref,{...maps.movements.get(ref),status:rule.replaced,replaced_by:replaced});
          }
        } else {
          put(maps.locations,k);
          result.push({first:firstUnit(part),length:BigInt(part.length),stride:part.stride,source_offset:BigInt(part.offset),
            source_step:1,source:{source_outpoint:outpoint(row),source_height:row.height,source_block_hash:row.block_hash,
              source_tx_index:row.tx_index,source_output_index:row.output_index,spending_txid:input.txid,
              spending_tx_index:input.tx_index,input_index:input.input_index}});
        }
        if (!rule.retain) put(maps.ranges,key([...position(row),part.range_index]));
      }
      if (!rule.retain) put(byOutput,id);
      return result;
    }
    function assign(tx, incoming) {
      const collector = flag(tx.shared,rule.collector);
      requireThat(!collector || incoming.length === 0, 'Collector has consumed inputs');
      const supply = collector ? (rule.combine === 'issued-first' ? mint.concat(fees) : fees.concat(mint)) : incoming.flat();
      const policy = collector && rule.settlement || rule;
      let total = 0n;
      for (const part of supply) {part.at=total; total+=part.length;}
      const sizes = tx.outputs.map(row=>amount(row[rule.quantity]));
      const results = sizes.map(()=>[]), unused = [];
      for (const {span,delta,destination,length,step} of partition(total,sizes,supply,policy)) {
        const part = {
          first:span.first+delta*BigInt(span.stride),length,stride:span.stride*step,source:span.source,
          source_offset:span.source_offset+delta*BigInt(span.source_step),source_step:span.source_step*step
        };
        if (destination !== null) results[destination].push(part);
        else if (collector) unused.push(part);
        else fees.push(part);
      }
      if (unused.length) {
        const {height,block_hash,tx_index,txid} = tx.shared;
        lost=remember({height,block_hash,tx_index,txid},unused,rule.unclaimed,lost,false);
      }
      return results;
    }
    function store(output, parts) {
      const {destination} = output;
      const status = output.status === 'unspent' ? output.status : output[rule.terminal];
      requireThat(typeof status === 'string' && status && status.length <= 64 &&
        (status !== 'unspent' || output.status === 'unspent'), 'Invalid terminal label');
      const point = outIdentity(output);
      if (destination !== undefined) point.destination = destination;
      remember(point,parts,status,0n,true);
    }
    return {remove,assign,store,progress:()=>({next_unit:(first+issued).toString(),lost:lost.toString()})};
  }

  // Find the greatest lower bound and then check interval coverage. Rebuild the
  // sorted index only after the current anchor changes (including after undo).
  function findIn(items, field, n) {
    let first = 0, last = items.length;
    while (first < last) {
      const mid = first + Math.floor((last - first) / 2);
      if (BigInt(items[mid][field]) <= n) first = mid + 1;
      else last = mid;
    }
    const entry = items[first-1];
    return entry && n < BigInt(entry[field]) + BigInt(entry.length) ? entry : null;
  }

  // Sparse propagation uses only previously selected portions and the funding
  // amounts of unmarked inputs. No global unit identities need to be minted.
  function carried(mark, rule, maps, byCoin, parent, seed, put) {
    const issued=amount(parent[rule.issue]), fees=[];
    let feeTotal=0n;
    const remove=(row,input)=>{
      const k=key(position(row));
      const parts=byCoin.get(k) || [];
      for (const part of parts) put(maps.marked,key([...position(row),part.range_index]));
      if (parts.length) put(byCoin,k);
      return {row,input,parts};
    };
    const assign=(tx,incoming)=>{
      const collector=flag(tx.shared,rule.collector);
      requireThat(!collector || incoming.length===0,'Collector has consumed inputs');
      const spans=[];
      let total=0n;
      if (collector) {
        total=issued+feeTotal;
        for (const piece of fees) spans.push({...piece,at:piece.at+(rule.combine==='issued-first' ? issued : 0n)});
      } else for (const {row,input,parts} of incoming) {
        const quantity=amount(row[rule.quantity]);
        for (const part of parts) {
          const begin=BigInt(part.offset), length=BigInt(part.length);
          requireThat(begin+length<=quantity,'Marked fragment outside funding amount');
          spans.push({at:total+begin,length,origin:BigInt(part.origin_offset),stride:part.origin_step,begin,
            source:{source_outpoint:outpoint(row),source_height:row.height,source_block_hash:row.block_hash,
              source_tx_index:row.tx_index,source_output_index:row.output_index,spending_txid:input.txid,
              spending_tx_index:input.tx_index,input_index:input.input_index}});
        }
        total+=quantity;
      }
      const sizes=tx.outputs.map(row=>amount(row[rule.quantity]));
      const results=sizes.map(()=>[]);
      let losses=0, moved=0n;
      const selected=spans.reduce((n,x)=>n+x.length,0n);
      for (const {span,delta,destination,offset,length,step} of partition(total,sizes,spans,collector && rule.settlement || rule)) {
        const origin=span.origin+delta*BigInt(span.stride);
        const begin=span.begin+delta;
        const stride=span.stride*step;
        moved+=length;
        if (destination===null && !collector) {
          fees.push({at:feeTotal+offset,length,origin,begin,stride,source:span.source});
          continue;
        }
        const output=destination===null ? null : tx.outputs[destination];
        const target=output ? outIdentity(output) : identity(tx.shared);
        const range_index=output ? results[destination].length : losses++;
        const piece={...target,...span.source,range_index,label:mark.label,
          event:!output ? 'lost' : collector ? 'fee_to_coinbase' : 'move',
          location:output ? output[mark.location] : rule.unclaimed,
          outpoint:output ? outpoint(output) : zero+':4294967295',
          offset:offset.toString(),length:length.toString(),source_offset:begin.toString(),source_step:step,
          origin_outpoint:mark.txid+':'+mark.output_index,origin_offset:origin.toString(),origin_step:stride};
        if (output) results[destination].push(piece);
        else put(maps.transfers,key([target.height,target.tx_index,'lost',range_index]),piece);
      }
      requireThat(moved===selected,'Marked quantity not conserved');
      if (!collector) feeTotal+=total-sizes.reduce((n,x)=>n+x,0n);
      return results;
    };
    function store(row,parts) {
      if (seed && row.txid===seed.txid && row.output_index===seed.output_index) {
        requireThat(!parts.length,'Selected interval would duplicate an active mark');
        parts.push(seed);
      }
      if (!parts.length) return;
      const active=[];
      for (const part of parts) {
        put(maps.transfers,key([...position(row),part.range_index]),part);
        if (row.status!=='unspent') continue;
        // A current fragment may rejoin adjacent pieces. Keep each source
        // separately in transfers, never invent one source for a merged row.
        const prior=active[active.length-1];
        if (prior && BigInt(prior.offset)+BigInt(prior.length)===BigInt(part.offset) &&
          prior.origin_step===part.origin_step &&
          BigInt(prior.origin_offset)+BigInt(prior.length)*BigInt(prior.origin_step)===BigInt(part.origin_offset)) {
          prior.length=(BigInt(prior.length)+BigInt(part.length)).toString();
        } else {
          const {outpoint,label,offset,length,location,origin_outpoint,origin_offset,origin_step}=part;
          active.push({...outIdentity(row),outpoint,label,offset,length,location,origin_outpoint,origin_offset,origin_step,
            range_index:active.length});
        }
      }
      if (active.length) {
        for (const part of active) put(maps.marked,key([...position(row),part.range_index]),part);
        put(byCoin,key(position(row)),active);
      }
    }
    return {remove,assign,store};
  }

  const sourceFields = {
    blocks:['height','block_hash','previous_hash','transaction_count'],
    transactions:['tx_index','txid','coinbase','input_count','output_count'],
    inputs:['input_index','prev_txid','prev_vout'],
    outputs:['output_index','value_sats','script_pubkey']
  };
  function declaration(source, names) {
    requireThat(source && typeof source === 'object' && !Array.isArray(source), 'Expected a rule object');
    const keys = names.split(' ');
    for (const name of Object.keys(source)) requireThat(keys.includes(name), 'Unknown rule option ' + name);
  }
  function checkDefinitions(recipe, engine) {
    declaration(recipe,'format name genesis undo formulas functions insert remove classify aggregate allocation savepoints counters distribution mark propagate retention');
    if(Object.hasOwn(recipe,'retention')){
      requireThat(recipe.insert&&(recipe.retention==='history'||recipe.retention==='current'),
        'Choose history or current retention for a keyed state rule.');
      requireThat(recipe.retention!=='current'||!recipe.allocation?.retain,
        'Current-only outputs need allocation.retain set to false for spent ranges.');
    }
    requireThat(Array.isArray(recipe.formulas), 'Expected state field formulas');
    for (const row of recipe.formulas) declaration(row,'source scope');
    if (recipe.insert) {
      declaration(recipe.remove,'key when carry');
      declaration(recipe.insert,'key when replace');
    }
    if (recipe.classify) for (const item of recipe.classify) declaration(item,'prefix length suffix kind encoding version hrp');
    const reserved = new Set(['status','spent_by','replaced_by','destination','kind','ranges','range_index',
      'funding_height','funding_block_hash','funding_tx_index','funding_output_index','next_unit','lost','recipe_revision']);
    const known = {}, literal = {};
    for (const scope of Object.keys(sourceFields)) {
      const parent = scope === 'blocks' ? [] : known[scope === 'transactions' ? 'blocks' : 'transactions'];
      const names = new Set([...sourceFields[scope],...parent]);
      const definitions = engine.fields.filter(f=>f.scope===scope);
      const originals = new Set(sourceFields[scope]);
      if (scope !== 'blocks') for (const key of literal[scope === 'transactions' ? 'blocks' : 'transactions']) originals.add(key);
      for (const field of definitions) {
        const id = field.name.toLowerCase();
        requireThat(!names.has(id) && !reserved.has(id), 'Invalid or reserved state field ' + id);
        names.add(id);
        originals.add(field.name);
      }
      for (const field of definitions) {
        for (const ref of field.references) requireThat(names.has(ref), 'Missing ' + ref + ' in ' + scope);
        requireThat(!field.priorFields.length, 'Earlier source rows must be supplied by Table');
      }
      if (scope === 'outputs' && recipe.classify) { originals.add('kind'); originals.add('destination'); }
      literal[scope] = originals;
      known[scope] = names;
    }
    requireThat(engine.fields.every(field=>Object.hasOwn(sourceFields,field.scope)), 'Unsupported state scope');
    const requireFields = (scope, names) => {
      requireThat(Object.hasOwn(literal,scope),'Invalid source scope');
      for (const id of names) {
        requireThat(literal[scope].has(id),
          'Invalid ' + scope + ' source ' + id);
      }
    };
    if (recipe.insert) {
      requireFields('inputs',[...recipe.remove.key,recipe.remove.when]);
      requireFields('outputs',[...recipe.insert.key,recipe.insert.when]);
      requireFields('transactions',[recipe.insert.replace]);
      if(Object.hasOwn(recipe.remove,'carry')){
        // Carry only explicitly chosen output fields. Never replace the identity
        // of a spending input with the position of its funding output.
        const extra=recipe.remove.carry;
        requireThat(Array.isArray(extra)&&extra.length<=32&&new Set(extra).size===extra.length&&
          extra.every(k=>typeof k==='string'&&k.length>0&&!literal.inputs.has(k)&&
            !['value_sats','script_pubkey','output_index','__proto__','prototype','constructor'].includes(k)),
          'Carried fields must be distinct output fields without input name conflicts');
        requireFields('outputs',extra);
      }
    }
    if (recipe.counters) {
      const labels=new Set();
      requireThat(Array.isArray(recipe.counters) && recipe.counters.length && recipe.counters.length <= 32,'Invalid counters');
      for (const c of recipe.counters) {
        declaration(c,'scope name when first step');
        requireThat(typeof c.name==='string' && /^[a-z_][a-z0-9_]{0,63}$/.test(c.name) &&
          !labels.has(c.name) && (c.step===1 || c.step===-1), 'Invalid counter name, duplicate or step');
        requireFields(c.scope,[c.when]);
        exact(c.first,true);
        labels.add(c.name);
      }
    }
    if (recipe.distribution) {
      const d=recipe.distribution;
      declaration(d,'scope count capacities input_order output_order reserve');
      requireFields(d.scope,[d.count]);
      distribute(0,d.capacities,d);
    }
    if (recipe.mark) {
      const m=recipe.mark;
      declaration(m,'txid output_index offset length label when location');
      requireThat(hash(m.txid) && index(m.output_index) && typeof m.label==='string' &&
        /^[a-z][a-z0-9_]{0,47}$/.test(m.label),'Invalid selected outpoint or label');
      const offset=amount(m.offset);
      requireThat(offset < maxMoney && (m.length===null || (amount(m.length)>0n && offset+amount(m.length)<=maxMoney)),
        'Invalid selected interval');
      requireFields('outputs',[m.when,m.location]);
    }
    if (recipe.propagate) {
      const p=recipe.propagate;
      declaration(p,'issue quantity collector input_order output_order reserve combine settlement unclaimed');
      requireThat(recipe.mark && !recipe.allocation,'Choose a mark and one allocation policy for this stream');
      validateRule(p);
      requireFields('blocks',[p.issue]);
      requireFields('transactions',[p.collector]);
      requireFields('outputs',[p.quantity]);
    }
    if (recipe.aggregate) {
      const {group,sum} = recipe.aggregate;
      declaration(recipe.aggregate,'group sum');
      requireFields('outputs',[group,sum]);
      requireThat(group !== sum && group !== 'count' && sum !== 'count','Ambiguous aggregate');
    }
    if (recipe.allocation) {
      const r = recipe.allocation;
      declaration(r,'issue first quantity collector input_order output_order reserve combine retain terminal replaced unclaimed settlement movements');
      amount(r.first);
      requireThat(typeof r.retain === 'boolean' && (!Object.hasOwn(r,'movements') || typeof r.movements === 'boolean') &&
        typeof r.replaced === 'string' && r.replaced.length > 0 && r.replaced.length <= 64, 'Invalid allocation rule');
      validateRule(r);
      requireFields('blocks',[r.issue]);
      requireFields('transactions',[r.collector]);
      requireFields('outputs',[r.quantity,r.terminal]);
      requireThat(r.replaced !== 'unspent' && r.unclaimed !== 'unspent','Invalid terminal label');
    }
    if (recipe.savepoints) {
      const {every,keep} = recipe.savepoints;
      declaration(recipe.savepoints,'every keep');
      requireThat(Array.isArray(every) && every.length > 0 && every.length <= 8 && index(keep) && keep > 0 &&
        keep <= 64 && every.every(n=>index(n) && n > 0 && n * keep - 1 <= recipe.undo), 'Savepoints exceed undo window');
    }
  }

  // Use the same canonical representation for head comparisons and cursors.
  const fingerprint = value => host.GatewayExpressions.ruleText(value);
  let integrity;
  function integrityPlan() {
    return integrity ??= host.GatewayExpressions.compile({columns:{},formulas:[
      {scope:'blocks',source:'digest = SHA256_TEXT(payload)'},
      {scope:'transactions',source:'digest = HASH256(payload)'}
    ]});
  }
  function digestText(value) {
    return integrityPlan().evaluate('blocks',{payload:value}).digest;
  }
  function reverseHex(bytes) {
    return bytes.match(/../g).reverse().join('');
  }
  function verifyHeader(header, block_hash, prior, list) {
    requireThat(typeof header === 'string' && /^[a-f0-9]{160}$/.test(header),'Invalid header bytes');
    const hash256 = payload => integrityPlan().evaluate('transactions',{payload}).digest;
    requireThat(reverseHex(hash256(header)) === block_hash && reverseHex(header.slice(8,72)) === prior,
      'Header bytes conflict with selected block or parent');
    if (!list) return;
    let layer = list.map(tx=>reverseHex(tx.shared.txid));
    while (layer.length > 1) {
      if (layer.length % 2) layer.push(layer[layer.length - 1]);
      const nodes = [];
      for (let i=0; i < layer.length; i+=2) nodes.push(hash256(layer[i]+layer[i+1]));
      layer = nodes;
    }
    requireThat(layer[0]===header.slice(72,136), 'Transaction identities conflict with the selected header');
  }
  function prepare(source) {
    const text = JSON.stringify(source);
    requireThat(text && text.length <= 120000, 'Expected a state recipe up to 120,000 characters');
    const recipe = JSON.parse(text);
    requireThat(recipe.format === format && hash(recipe.genesis), 'Unknown stream format or missing Genesis');
    requireThat(index(recipe.undo) && recipe.undo <= 4096, 'Invalid undo window');
    requireThat(recipe.insert || recipe.counters || recipe.distribution || recipe.mark,'Declare at least one state rule');
    if (recipe.insert || recipe.remove || recipe.aggregate || recipe.classify || recipe.allocation || recipe.propagate) {
      for (const side of [recipe.insert,recipe.remove]) {
        requireThat(Array.isArray(side?.key) && side.key.length > 0 && side.key.length <= 8 &&
          side.key.every(n => typeof n === 'string' && n.length <= 64) && typeof side.when === 'string',
          'Expected ordered field names for the state key and a condition');
      }
      requireThat(recipe.insert.key.length === recipe.remove.key.length,'State key widths differ');
    }
    const {engine, revision} = host.GatewayExpressions.statePlan(recipe);
    checkDefinitions(recipe,engine);
    const derive = (scope, row, pos) => {
      Object.assign(row,engine.evaluate(scope,row,{position:pos}));
      // Preserve the types of parent calculations while children evaluate.
      // Only serialize exact integers at the final public row boundary.
      if (scope==='inputs' || scope==='outputs')
        for (const name of Object.keys(row)) row[name]=serialized(row[name]);
      return row;
    };
    const classify = classifier(recipe.classify);
    return {recipe, derive, classify, revision};
  }

  function ordered(block, selectedHash, derive, classify, outputOnly = false, scope = 'outputs') {
    const {height, block_hash, transactions} = block;
    for (const name of ['height','block_hash','previous_hash','header_hex','transaction_count']) {
      if (Object.hasOwn(block,name) && block.header && Object.hasOwn(block.header,name))
        requireThat(block[name] === block.header[name], 'Conflicting header ' + name);
    }
    const previous_hash = block.previous_hash ?? block.header?.previous_hash;
    requireThat(index(height) && hash(block_hash) && block_hash === selectedHash && hash(previous_hash),
      'Block does not match the selected header');
    const vector = (array, count) => {
      requireThat(Array.isArray(array) && array.length === count && count > 0, 'Incomplete or empty source vector');
      return array;
    };
    const parent = derive('blocks', {height, block_hash, previous_hash, transaction_count:block.transaction_count}, height);
    if (scope==='blocks') {
      const header=block.header_hex ?? block.header?.header_hex;
      if (header!==undefined) verifyHeader(header,block_hash,previous_hash);
      return {parent,list:[]};
    }
    const txids = new Set();
    const list = vector(transactions, block.transaction_count).map((tx, tx_index) => {
      const {txid, coinbase, input_count, output_count} = tx;
      requireThat(tx_index === tx.tx_index && hash(txid) && coinbase === (tx_index === 0) &&
        index(output_count) && output_count>0 && index(input_count) && input_count>0 &&
        (!coinbase || input_count === 1),'Invalid transaction identity, order or coinbase');
      requireThat(!txids.has(txid), 'Duplicate transaction identity within a block');
      txids.add(txid);
      for (const name of ['height','block_hash','previous_hash','transaction_count']) {
        if (Object.hasOwn(tx,name)) requireThat(tx[name] === parent[name], 'Conflicting transaction ' + name);
      }
      const shared = derive('transactions', {...parent, tx_index, txid, coinbase, input_count, output_count}, tx_index);
      if (scope==='transactions') return {shared};
      const check = (row, field, i) => {
        requireThat(row[field] === i, 'Missing or reordered ' + field);
        for (const name of ['height','block_hash','tx_index','txid','coinbase','input_count','output_count']) {
          if (Object.hasOwn(row,name)) requireThat(row[name] === shared[name], 'Conflicting ' + name);
        }
      };
      const inputs = outputOnly ? [] : vector(tx.inputs, input_count).map((row, input_index) => {
        check(row, 'input_index', input_index);
        const {prev_txid, prev_vout} = row;
        requireThat(hash(prev_txid) && index(prev_vout) &&
          (prev_txid === zero && prev_vout === 0xffffffff) === coinbase, 'Invalid input reference');
        return derive('inputs', {...shared, input_index, prev_txid, prev_vout}, input_index);
      });
      if (scope==='inputs') return {shared,inputs};
      let total = 0n;
      const outputs = vector(tx.outputs, output_count).map((row, output_index) => {
        check(row, 'output_index', output_index);
        const {script_pubkey} = row;
        requireThat(typeof script_pubkey === 'string' && script_pubkey.length <= 8000000 &&
          script_pubkey.length % 2 === 0 && !/[^a-f0-9]/.test(script_pubkey), 'Missing or invalid output script');
        if (Object.hasOwn(row,'script_length')) requireThat(row.script_length === script_pubkey.length / 2, 'Conflicting script length');
        const value_sats = amount(row.value_sats);
        total += value_sats;
        requireThat(total <= maxMoney, 'Transaction output total exceeds money range');
        const fields = derive('outputs', {...shared, output_index, value_sats, script_pubkey}, output_index);

        if (classify) Object.assign(fields,classify(script_pubkey));
        return fields;
      });
      return {shared, inputs, outputs, total};
    });
    const header = block.header_hex ?? block.header?.header_hex;
    if (header !== undefined) verifyHeader(header,block_hash,previous_hash,list);
    return {parent, list};
  }

  function requiredScope(recipe) {
    if (recipe.insert || recipe.mark) return 'outputs';
    const scopes = [...(recipe.counters || []),recipe.distribution].filter(Boolean).map(x=>x.scope);
    return scopes.includes('outputs') ? 'outputs' : scopes.includes('inputs') ? 'inputs' :
      scopes.includes('transactions') ? 'transactions' : 'blocks';
  }
  function *sourceRows(parent,list,scope) {
    if (scope === 'blocks') {yield [[parent.height],parent]; return;}
    for (const tx of list) {
      const pos=[parent.height,tx.shared.tx_index];
      if (scope==='transactions') yield [pos,tx.shared];
      else for (const [index,row] of tx[scope].entries()) yield [[...pos,index],row];
    }
  }
  function identity(row) {
    const point = {};
    for (const name of ['height','block_hash','tx_index','txid','input_index','output_index']) {
      if (Object.hasOwn(row,name)) point[name]=row[name];
    }
    return point;
  }
  function *distributedRows(parent,list,d) {
    for (const [coordinates,row] of sourceRows(parent,list,d.scope)) {
      for (const [range_index,part] of distribute(row[d.count],d.capacities,d).entries())
        yield [key([...coordinates,range_index]),{...identity(row),range_index,...part}];
    }
  }
  function seedRow(mark,list) {
    const tx=list.find(tx=>tx.shared.txid===mark.txid);
    if (!tx) return null;
    const row=tx.outputs[mark.output_index];
    requireThat(row,'No such output on selected transaction');
    if (!flag(row,mark.when)) return null;
    const total=amount(row.value_sats), offset=amount(mark.offset);
    const length=mark.length===null ? total-offset : amount(mark.length);
    requireThat(length>0n && offset+length<=total,'Selected interval outside source output');
    const point=outpoint(row);
    const location=row[mark.location];
    requireThat(typeof location==='string' && location.length>0 && location.length<=64,'Invalid mark location');
    return {...outIdentity(row),range_index:0,label:mark.label,event:'seed',location,outpoint:point,
      length:length.toString(),offset:offset.toString(),source_outpoint:point,source_offset:offset.toString(),
      source_step:1,origin_outpoint:point,origin_offset:offset.toString(),origin_step:1};
  }

  // Creation-only projections work on isolated blocks. Running counters and
  // carried balances require an ordered prefix and are never inferred here.
  function project(source, block, selectedHash) {
    const {recipe,derive,classify} = prepare(source);
    const {parent,list} = ordered(block, selectedHash, derive, classify, recipe.distribution?.scope !== 'inputs',requiredScope(recipe));
    let rows;
    if (recipe.mark) rows=[seedRow(recipe.mark,list)].filter(Boolean);
    else if (recipe.distribution) rows=[...distributedRows(parent,list,recipe.distribution)].map(x=>x[1]);
    else {
      requireThat(!recipe.counters,'Counters require complete history');
      rows=list.flatMap(tx=>tx.outputs.filter(row=>!classify || row.destination!==null));
    }
    return {height:block.height,block_hash:block.block_hash,rows};
  }

  function rowOrder(a,b) {
    for (const field of ['height','tx_index','input_index','output_index','range_index']) {
      const delta = (a[field] ?? -1) - (b[field] ?? -1);
      if (delta) return delta;
    }
    return 0;
  }

  function create(source, restore, limits) {
    const {recipe, derive, classify, revision} = prepare(source);
    const maps = {anchors:new Map()};
    // Historic spends and creation rows are optional. Explicit sibling
    // results, e.g. payments and balance groups, have independent lifetimes.
    const currentOnly=recipe.retention==='current';
    if(recipe.insert){
      maps.live=new Map();
      if(!currentOnly)Object.assign(maps,{history:new Map(),spends:new Map()});
    }
    if (classify) maps.payments = new Map();
    if (recipe.aggregate) maps.balances = new Map();
    if (recipe.allocation) Object.assign(maps,{ranges:new Map(),locations:new Map(),losses:new Map()});
    if (recipe.allocation?.movements) maps.movements = new Map();
    if (recipe.counters) maps.counters = new Map();
    if (recipe.distribution) maps.distribution = new Map();
    if (recipe.mark) maps.marks = new Map();
    if (recipe.propagate) Object.assign(maps,{transfers:new Map(),marked:new Map()});
    const byOutput = new Map(), byCoin = new Map(), sequences = new Map();
    let indexedTip, sortedLocations;
    const holdings = new Map(), count = new Map(), current = new Map(), undo = [];
    let tip = null;
    // A long scan can span many individually bounded input chunks. Account
    // for the retained result across chunks. Failed blocks never commit usage.
    const primary=limits && new Set(Object.values(maps));
    const utf8=limits && new TextEncoder();
    let usage={rows:0,bytes:0};
    function measure(total,row,sign) {
      if (row===undefined) return;
      total.rows+=sign;
      total.bytes+=sign*utf8.encode(JSON.stringify(row)).length;
      requireThat(total.rows<=limits.rows && total.bytes<=limits.bytes,
        'State result exceeds the row or byte limit. Choose a shorter range.');
    }
    function remeasure() {
      if (!limits) return;
      usage={rows:0,bytes:0};
      for (const table of primary) for (const row of table.values()) measure(usage,row,1);
    }
    // Save primary data and the bounded undo journal only. Rebuild secondary
    // indexes locally on restart, without evaluating any earlier block again.
    let restoredHeight = -1;
    function rebuildIndexes() {
      for (const map of [byOutput,byCoin,sequences,holdings,count,current]) map.clear();
      const anchor = height=>maps.anchors.get(key([height]));
      const check = ok=>requireThat(ok,'Inconsistent checkpoint history');
      for (const [id,row] of maps.history || []) {
        check(id===key(position(row)) && hash(row.txid));
        const out=key([row.txid,row.output_index]);
        const prior=maps.history.get(current.get(out));
        if (!prior || prior.height<row.height) current.set(out,id);
        if (recipe.allocation && (recipe.allocation.retain || row.status==='unspent' || row.status==='excluded'))
          byOutput.set(id,[]);
        if (row.status==='unspent') check(maps.live.get(key(fields(row,recipe.insert.key)))?.height===row.height);
      }
      for (const [k,row] of maps.live || []) {
        check(k===key(fields(row,recipe.insert.key)) && row.status==='unspent' &&
          (currentOnly||maps.history.get(key(position(row)))?.status==='unspent'));
        if(currentOnly){
          const out=key([row.txid,row.output_index]);
          check(hash(row.txid)&&!current.has(out));
          current.set(out,k);
          if(recipe.allocation)byOutput.set(key(position(row)),[]);
        }
        count.set(row.txid,(count.get(row.txid)||0)+1);
        if (!recipe.aggregate || row[recipe.aggregate.group]===null) continue;
        const bucket=key([row[recipe.aggregate.group]]);
        if (!holdings.has(bucket)) holdings.set(bucket,new Map());
        holdings.get(bucket).set(k,row);
        check(maps.balances.has(bucket));
      }
      for (const [bucket,row] of maps.balances || []) {
        const {group,sum}=recipe.aggregate;
        const members=holdings.get(bucket);
        let total=0n;
        if (members) for (const member of members.values()) total+=amount(member[sum]);
        check(bucket===key([row[group]]) && row.count===(members?.size||0) && row[sum]===total.toString());
      }
      for (const row of maps.counters?.values() || []) {
        const rule=recipe.counters.find(c=>c.name===row.window);
        check(rule && exact(row.sequence,true)===(sequences.get(rule.name)??exact(rule.first,true)));
        sequences.set(rule.name,BigInt(row.sequence)+BigInt(rule.step));
      }
      for (const [table,by] of [[maps.ranges,byOutput],[maps.marked,byCoin]]) {
        if (!table) continue;
        for (const [k,row] of table) {
          const id=key(position(row));
          check(k===key([...position(row),row.range_index]));
          if(currentOnly&&by===byOutput){
            const loc=maps.locations.get(key([row.start]));
            check(loc&&key(position(loc))===id&&loc.range_index===row.range_index);
            if(!by.has(id)&&loc.status!=='unspent')by.set(id,[]);
          }
          if (by===byCoin && !by.has(id)) by.set(id,[]);
          check(by.has(id));
          by.get(id).push(row);
        }
        for (const parts of by.values()) {
          parts.sort((a,b)=>a.range_index-b.range_index);
          check(parts.every((row,i)=>i===row.range_index));
        }
      }
      for (const row of maps.spends?.values() || []) {
        const old=maps.history.get(key([row.funding_height,row.funding_tx_index,row.funding_output_index]));
        check(anchor(row.funding_height)?.block_hash===row.funding_block_hash &&
          old?.txid===row.prev_txid && old.output_index===row.prev_vout && old.spent_by?.txid===row.txid &&
          old.spent_by.input_index===row.input_index);
      }
    }
    function *checkpoint(at) {
      checked('anchors',at);
      const names=new Map();
      for (const [name,table] of Object.entries(maps)) {
        names.set(table,name);
        yield [name,table.size];
        yield* table;
      }
      for (const entry of undo) {
        // A missing prior value means the key was inserted by this block.
        yield ['undo',entry.log.reduce((n,[table])=>n+Number(names.has(table)),0)];
        for (const [table,k,prior] of entry.log) {
          const name=names.get(table);
          if (name) yield prior===undefined ? [name,k] : [name,k,prior];
        }
      }
    }
    if (restore) {
      // Reconstruction is private to this fresh engine until all checks pass.
      const {head,records}=restore;
      const check=ok=>requireThat(ok,'Invalid or incomplete state checkpoint');
      const read=()=>{
        const item=records.next();
        check(!item.done && Array.isArray(item.value));
        return item.value;
      };
      const size=name=>{
        const record=read();
        check(record.length===2 && record[0]===name && index(record[1]));
        return record[1];
      };
      requireThat(head.recipe_revision===revision,'The checkpoint recipe changed. Rebuild from Genesis.');
      for (const [name,table] of Object.entries(maps)) {
        const n=size(name);
        if (name==='anchors') check(n===head.height+1);
        for (let i=0;i<n;i++) {
          const item=read(),[k,row]=item;
          check(item.length===2 && typeof k==='string' && !table.has(k) && row && typeof row==='object');
          if (name==='anchors') {
            check(k===key([i]) && row.height===i && row.recipe_revision===revision && hash(row.block_hash) &&
              (i ? row.previous_hash===tip.block_hash : row.previous_hash===zero && row.block_hash===recipe.genesis));
            tip=row;
          } else if (name!=='balances') {
            check(index(row.height) && hash(row.block_hash) && maps.anchors.get(key([row.height]))?.block_hash===row.block_hash);
          }
          table.set(k,row);
        }
      }
      check(tip && fingerprint(tip)===fingerprint(head));
      for (let h=Math.max(0,tip.height+1-recipe.undo);h<=tip.height;h++) {
        const n=size('undo'), log=[];
        for (let i=0;i<n;i++) {
          const item=read(),[name,k,prior]=item;
          check((item.length===2 || item.length===3 && prior && typeof prior==='object') &&
            Object.hasOwn(maps,name) && typeof k==='string');
          if (name==='anchors') check(i===n-1 && k===key([h]) && item.length===2);
          log.push([maps[name],k,prior]);
        }
        check(log.at(-1)?.[0]===maps.anchors);
        undo.push({log,tip:h ? maps.anchors.get(key([h-1])) : null});
      }
      check(records.next().done);
      restoredHeight=tip.height;
      rebuildIndexes();
      remeasure();
    }
    function apply(block, selectedHash) {
      const outputOnly = !recipe.insert && !recipe.counters?.some(c=>c.scope==='inputs') && recipe.distribution?.scope!=='inputs';
      const {parent, list} = ordered(block, selectedHash, derive, classify,outputOnly,requiredScope(recipe));
      const {height, block_hash, previous_hash} = parent;
      requireThat(tip ? height === tip.height + 1 && previous_hash === tip.block_hash :
        height === 0 && block_hash === recipe.genesis && previous_hash === zero,
        'Missing or disconnected history. Apply complete blocks from Genesis in order');
      const log = [], write = writer(log,currentOnly), pending={...usage};
      const put = !limits ? write : (table,k,row)=>{
        if (primary.has(table)) {
          measure(pending,table.get(k),-1);
          measure(pending,row,1);
        }
        write(table,k,row);
      };
      const seed = recipe.mark && seedRow(recipe.mark,list);
      const ranges = recipe.allocation && allocator(recipe.allocation,maps,byOutput,parent,tip,put);
      const carry = recipe.propagate && carried(recipe.mark,recipe.propagate,maps,byCoin,parent,seed,put);
      const plan = recipe.allocation || recipe.propagate;
      const assignment = ranges || carry;
      const change = (k, output, add) => {
        put(maps.live, k, add ? output : undefined);
        if(currentOnly)put(current,key([output.txid,output.output_index]),add?k:undefined);
        const n = (count.get(output.txid) || 0) + (add ? 1 : -1);
        put(count, output.txid, n || undefined);
        if (!recipe.aggregate) return;
        const {group, sum} = recipe.aggregate;
        requireThat(Object.hasOwn(output,group) && Object.hasOwn(output,sum), 'Missing aggregate source');
        const value = output[group];
        if (value === null) return;
        const bucket = key([value]);
        const prior = maps.balances.get(bucket);
        const members = holdings.get(bucket) || new Map();
        if (!holdings.has(bucket)) put(holdings, bucket, members);
        put(members, k, add ? output : undefined);
        const total = BigInt(prior?.[sum] ?? 0) + (add ? 1n : -1n) * amount(output[sum]);
        requireThat(total >= 0n, 'Negative group total');
        put(maps.balances, bucket, {[group]:value, [sum]:total.toString(), count:members.size});
      };
      const retire = (k, old, reason, details) => {
        change(k, old, false);
        if(!currentOnly)put(maps.history, key(position(old)), {...old, status:reason, ...details});
      };
      const process = tx => {
        const {shared,inputs,outputs,total} = tx;
        const incoming = [];
        const {txid,tx_index,coinbase} = shared;
        let inputTotal = 0n;
        for (const input of inputs) {
          if (!flag(input, recipe.remove.when)) continue;
          const k = key(fields(input, recipe.remove.key));
          const previous = maps.live.get(k);
          requireThat(previous, 'Unknown or already consumed input at transaction ' + tx_index + ', input ' + input.input_index);
          requireThat(previous.txid===input.prev_txid && previous.output_index===input.prev_vout,
            'State key conflicts with the input funding reference');
          inputTotal += BigInt(previous.value_sats);
          requireThat(inputTotal <= maxMoney, 'Transaction input total exceeds money range');
          const spent_by = {height,block_hash,tx_index,txid,input_index:input.input_index};
          if (assignment) incoming.push(assignment.remove(previous,input));
          retire(k, previous, 'spent', {spent_by});
          if(!currentOnly)put(maps.spends, key([height,tx_index,input.input_index]), {
            ...input, funding_height:previous.height, funding_block_hash:previous.block_hash,
            funding_tx_index:previous.tx_index, funding_output_index:previous.output_index,
            value_sats:previous.value_sats,script_pubkey:previous.script_pubkey,
            ...Object.fromEntries((recipe.remove.carry||[]).map(k=>[k,previous[k]]))
          });
        }
        requireThat(coinbase || total <= inputTotal, 'Transaction outputs exceed input value');
        const allocation = assignment && assignment.assign(tx,incoming);
        let remaining = count.get(txid) || 0;
        requireThat(!remaining || flag(shared, recipe.insert.replace), 'Duplicate transaction with live outputs');
        for (const output of outputs) {
          const k = key(fields(output, recipe.insert.key));
          const admitted = flag(output, recipe.insert.when);
          const old = maps.live.get(k);
          if (old) {
            requireThat(admitted && remaining && old.txid === txid && old.height < height &&
              old.output_index === output.output_index && old.script_pubkey === output.script_pubkey &&
              old.value_sats === output.value_sats && old.output_count === output.output_count,
              'Duplicate live key or incomplete replacement');
            const replaced_by = {height,block_hash,tx_index,output_index:output.output_index};
            if (assignment) assignment.remove(old,null,replaced_by);
            retire(k, old, 'replaced', {replaced_by});
            remaining--;
          }
          const row = {...output, status:admitted ? 'unspent' : 'excluded'};
          const id = key(position(row));
          if(!currentOnly){
            put(maps.history, id, row);
            put(current, key([row.txid,row.output_index]), id);
          }
          if (classify && output.destination !== null) put(maps.payments, id, output);
          if (admitted) change(k, row, true);
          if (assignment) assignment.store(row,allocation[output.output_index]);
          if(currentOnly&&ranges&&!admitted&&!byOutput.get(id)?.length)put(byOutput,id);
        }
        requireThat(!remaining, 'Incomplete replacement of older transaction');
      };
      try {
        if (seed) {
          const label=key([seed.label]);
          requireThat(!maps.marks.has(label), 'Duplicate marked outpoint in selected history');
          put(maps.marks,label,seed);
        }
        for (const c of recipe.counters || []) {
          for (const [coordinates,row] of sourceRows(parent,list,c.scope)) {
            if (!flag(row,c.when)) continue;
            const n=exact(sequences.get(c.name) ?? c.first,true);
            put(maps.counters,key([c.name,...coordinates]),{...identity(row),window:c.name,sequence:n.toString()});
            put(sequences,c.name,n+BigInt(c.step));
          }
        }
        if (recipe.distribution) for (const [k,row] of distributedRows(parent,list,recipe.distribution))
          put(maps.distribution,k,row);
        if (recipe.insert) for (const tx of plan ? orderedTransactions(list,plan) : list) process(tx);
        const next = {height, block_hash, previous_hash, recipe_revision:revision, ...(ranges ? ranges.progress() : {})};
        put(maps.anchors, key([height]), next);
        undo.push({log, tip});
        if (undo.length > recipe.undo) undo.shift();
        tip = next;
        usage=pending;
        return {...next};
      } catch (error) {
        reverse(log);
        throw error;
      }
    }
    function rewind(anchor) {
      requireThat(anchor && index(anchor.height) && equal(maps.anchors.get(key([anchor.height])), anchor),
        'Unknown recovery anchor');
      requireThat(tip.height - anchor.height <= undo.length, 'Recovery window exceeded. Rebuild from Genesis');
      while (tip.height > anchor.height) {
        const entry = undo.pop();
        reverse(entry.log);
        tip = entry.tip;
      }
      if (tip.height < restoredHeight) {
        rebuildIndexes();
        restoredHeight=tip.height;
      }
      remeasure();
      return {...tip};
    }
    function checked(name, at) {
      requireThat(Object.hasOwn(maps,name), 'Unknown output table');
      requireThat(equal(tip, at), 'Missing or stale chain anchor');
      return maps[name];
    }
    // Adjacency is built only on demand. An edge carries both its source
    // position and its destination. Look up a unit by interval at each hop.
    let links;
    function adjacency() {
      if (links?.tip===tip) return links;
      const forward=new Map(), reverse=new Map(), roots=[];
      const collect=(map,coords,row)=>{
        const id=key(coords);
        if (!map.has(id)) map.set(id,[]);
        map.get(id).push(row);
      };
      const compare=(a,b)=>Number(a.start)-Number(b.start);
      for (const row of maps.movements.values()) {
        if (row.source_outpoint) collect(forward,[row.source_height,row.source_tx_index,row.source_output_index],row);
        else roots.push(row);
        if (row.outpoint) collect(reverse,position(row),row);
      }
      for (const groups of [forward,reverse]) for (const group of groups.values()) group.sort(compare);
      links={tip,forward,reverse,roots:roots.sort(compare)};
      return links;
    }
    function locate(number,at) {
      checked('locations',at);
      const n=amount(number);
      if (indexedTip!==tip) {
        sortedLocations=[...maps.locations.values()].sort((a,b)=>Number(a.start)-Number(b.start));
        indexedTip=tip;
      }
      const match=findIn(sortedLocations,'start',n);
      return match ? clone({...match,number:n.toString(),offset:unitOffset(match,n).toString()}) : null;
    }
    function trace(number,at,{direction='forward',limit=100,cursor=null}={}) {
      checked('movements',at);
      requireThat(['forward','reverse'].includes(direction) && index(limit) && limit>0 && limit<=1000,
        'Choose forward or reverse and 1 to 1000 movements');
      const n=amount(number);
      const anchor={height:tip.height,block_hash:tip.block_hash,recipe_revision:revision};
      const coord=m=>[m.height,m.tx_index,m.output_index ?? 'lost',m.range_index];
      const check=components=>digestText(fingerprint([anchor,n.toString(),direction,components]));
      if (cursor) {
        requireThat(Array.isArray(cursor.next) && cursor.next.length===4 && cursor.check===check(cursor.next),
          'Stale or invalid movement cursor');
      }
      const end=locate(n,at);
      const result={anchor,number:n.toString(),rows:[],known:!!end,next_cursor:null};
      if (!end) return result;
      const {forward,reverse,roots}=adjacency();
      const step=direction==='forward';
      const endKey=key(coord(end));
      let row=cursor ? maps.movements.get(key(cursor.next)) :
        step ? findIn(roots,'start',n) : maps.movements.get(endKey);
      requireThat(row && BigInt(row.start)<=n && n<BigInt(row.start)+BigInt(row.length),'Missing movement at this position');
      while (row) {
        const offset=unitOffset(row,n);
        const sourceOffset=BigInt(row.source_offset)+(offset-BigInt(row.offset))*BigInt(row.source_step);
        result.rows.push({...row,unit_offset:offset.toString(),source_unit_offset:sourceOffset.toString()});
        if (step ? key(coord(row))===endKey : !row.source_outpoint) break;
        const coords=step ? position(row) : [row.source_height,row.source_tx_index,row.source_output_index];
        const next=findIn((step?forward:reverse).get(key(coords)) || [],'start',n);
        requireThat(next,'Missing intermediate movement');
        const from=step?row:next, to=step?next:row;
        const source=BigInt(to.source_offset)+(unitOffset(to,n)-BigInt(to.offset))*BigInt(to.source_step);
        requireThat(from.block_hash===to.source_block_hash && from.outpoint===to.source_outpoint &&
          unitOffset(from,n)===source,'Inconsistent movement evidence');
        if (result.rows.length>=limit) {
          const target=coord(next);
          result.next_cursor={next:target,check:check(target)};
          break;
        }
        row=next;
      }
      return clone(result);
    }
    return Object.freeze({
      apply,rewind,revision,locate,trace,checkpoint,head:()=>tip && {...tip},tables:()=>Object.keys(maps),
      savepoints(at) {
        checked('anchors',at);
        const points = new Map();
        if (recipe.savepoints) for (const stride of recipe.savepoints.every) {
          let height = tip.height - tip.height % stride;
          for (let i=0; i < recipe.savepoints.keep && height >= 0; i++,height-=stride) {
            const entry = maps.anchors.get(key([height]));
            if (entry && tip.height - height <= undo.length) points.set(height,entry);
          }
        }
        return clone([...points.values()].sort((a,b)=>a.height-b.height));
      },
      size:(name,at)=>checked(name,at).size,
      entries(name,at) {
        const items = [...checked(name,at).values()];
        // Internal insertion order changes on rewind and when the collector is
        // processed last. Emit original coordinates in every visible table.
        if (name === 'balances') {
          const group = recipe.aggregate.group;
          items.sort((a,b)=>a[group]<b[group] ? -1 : a[group]>b[group] ? 1 : 0);
        } else if (name === 'locations' || name === 'losses') items.sort((a,b)=>Number(a.start)-Number(b.start));
        else items.sort(rowOrder);
        return clone(items);
      },
      get:(name,parts,at)=>clone(checked(name,at).get(key(parts)) ?? null),

      intervals(outputPosition, at) {
        checked('ranges',at);
        const k = key(outputPosition);
        const parts = byOutput.get(k);
        if(currentOnly){
          if(!parts)return {state:'unknown',retained:false,ranges:[]};
          const state=parts.length?maps.locations.get(key([parts[0].start]))?.status:'unspent';
          return {state:state??'unknown',retained:false,ranges:clone(parts)};
        }
        const row = maps.history.get(k);
        if (!row || !parts) return {state:'unknown',retained:false,ranges:[]};
        const state = row.status === 'excluded' ? row[recipe.allocation.terminal] :
          row.status === 'replaced' ? recipe.allocation.replaced :
          row.status === 'spent' ? 'historical' : row.status;
        return {state,retained:row.status === 'spent',ranges:clone(parts)};
      },
      at(outputPosition, offset, at) {
        checked('ranges',at);
        const n = amount(offset);
        const match = findIn(byOutput.get(key(outputPosition)) || [],'offset',n);
        return match ? clone({...match, offset:n.toString(), number:unitNumber(match,n).toString()}) : null;
      },
      holdings(value, at) {
        checked('balances',at);
        return clone([...(holdings.get(key([value]))?.values() || [])].sort(rowOrder));
      },
      status(txid, outputIndex, at) {
        if (!maps.live || !equal(tip,at)) return 'unknown';
        const id = current.get(key([txid,outputIndex]));
        return (currentOnly?maps.live:maps.history).get(id)?.status ?? 'unknown';
      }
    });
  }
  const api = Object.freeze({create,project,distribute});
  host.GatewayTableState = api;
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
})(typeof window === 'undefined' ? globalThis : window);
