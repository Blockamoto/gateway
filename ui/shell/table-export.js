'use strict';
// Pure Table export helpers. The caller binds each page and the coverage spans
// to one field selection, verified chain and revision, and chooses the filename.
(function(host) {
  const limits = Object.freeze({
    maxRows:150000, maxBytes:64*1024*1024, pageSize:200,
    maxColumns:512, maxCells:4000000, maxDepth:32, maxSpans:150000
  });
  const assert = (condition, message) => { if (!condition) throw Error(message); };
  const index = n => Number.isSafeInteger(n) && n >= 0;
  const record = v => {
    if (!v || typeof v !== 'object' || Array.isArray(v)) return false;
    const proto = Object.getPrototypeOf(v);
    return proto === null || Object.getPrototypeOf(proto) === null;
  };

  // Inclusive block heights. Spans may come from a larger saved interval, be
  // unordered, overlap or be adjacent. Never infer coverage from row counts.
  function coverage({from, to, spans}) {
    const valid = (a,b) => index(a) && index(b) && a <= b && b <= 0x7fffffff;
    assert(valid(from,to), 'Invalid export height range.');
    assert(Array.isArray(spans) && spans.length <= limits.maxSpans, 'Invalid coverage spans.');
    const saved = [];
    for (const span of spans) {
      assert(record(span) && valid(span.from,span.to), 'Invalid coverage span.');
      if (span.to >= from && span.from <= to) saved.push(span);
    }
    const missing = [];
    let next = from;
    for (const span of saved.sort((a,b)=>a.from-b.from)) {
      if (span.from > next) missing.push({from:next,to:span.from-1});
      next = Math.max(next,span.to+1);
      if (next > to) break;
    }
    if (next <= to) missing.push({from:next,to});
    return missing;
  }

  const utf8 = new TextEncoder();
  const bytesError = 'Export exceeds 64 MiB. Select a smaller range.';
  const stringify = value => JSON.stringify(value, (_,v)=>typeof v === 'bigint' ? v.toString() : v);
  // Bound both the retained source and the final file. Count before expanding
  // nested objects or escaped strings into one potentially very large line.
  function budget() {
    let bytes = limits.maxBytes, cells = limits.maxCells;
    const parents = new Set();
    function use(count) {
      bytes -= count;
      assert(bytes >= 0,bytesError);
    }
    function string(s) {
      use(s.length+2);
      if (/["\\\x00-\x1f\u0080-\uffff]/.test(s)) {
        for (let i=0; i<s.length; i++) {
          const c = s.charCodeAt(i);
          if (c < 32) use([8,9,10,12,13].includes(c) ? 1 : 5);
          else if (c===34 || c===92) use(1);
          else if (c>=0xd800 && c<=0xdfff) {
            const next=s.charCodeAt(++i);
            assert(c<=0xdbff && next>=0xdc00 && next<=0xdfff,'Invalid Unicode in exported data.');
            use(2);
          } else if (c>=128) use(c<2048 ? 1 : 2);
        }
      }
    }
    function inspect(v,level) {
      assert(level <= limits.maxDepth,'Export exceeds the nesting limit.');
      assert(--cells >= 0,'Too many values to export. Select a smaller range.');
      if (v===null) return use(4);
      switch (typeof v) {
        case 'boolean': return use(v ? 4 : 5);
        case 'string': return string(v);
        case 'number':
          assert(Number.isFinite(v) && (!Number.isInteger(v) || Number.isSafeInteger(v)),
            'Invalid or inexact number. Supply large integers as strings or BigInts.');
          return use(String(v).length);
        case 'bigint': return string(v.toString());
        case 'object': break;
        default: throw Error('Export requires JSON data or BigInts.');
      }
      const list = Array.isArray(v);
      assert((list || record(v)) && !parents.has(v),'Invalid or cyclic export data.');
      assert(!Object.getOwnPropertySymbols(v).length, 'Unexpected symbol in exported data.');
      parents.add(v);
      use(2);
      if (list) assert(v.length<=cells,'Too many values to export.');
      const keys = Object.keys(v);
      assert(keys.length === Object.getOwnPropertyNames(v).length-(list?1:0),
        'Hidden properties cannot be exported.');
      if (list) assert(keys.length===v.length,'Expected a dense array.');
      for (let i=0; i<keys.length; ++i) {
        const k=keys[i], entry=Object.getOwnPropertyDescriptor(v,k);
        assert(Object.hasOwn(entry,'value'),'Computed accessors cannot be exported.');
        if (i) use(1);
        if (list) assert(k===String(i),'Expected a dense array.');
        else { string(k); use(1); }
        inspect(entry.value,level+1);
      }
      parents.delete(v);
    }
    return row => {
      assert(record(row),'Expected a row object.');
      inspect(row,0);
      use(1);
    };
  }

  // CSV is a spreadsheet view. Null and absent cells are empty. Nested values
  // use compact JSON. A literal apostrophe prefixes untrusted formula triggers,
  // zero-padded identifiers, exponents and values at risk of Excel rounding.
  // This also applies to column names. Use JSON for lossless interchange.
  function csvCell(v) {
    if (v==null) return '';
    let s = typeof v==='object' ? stringify(v) : String(v);
    const text = typeof v==='string';
    const risk = text && (/^[\s\p{Cc}\p{Cf}]*[=+\-@＝＋－＠]/u.test(s) ||
      /^[\s\p{Cc}\p{Cf}]*[\r\n\t]/u.test(s) ||
      /^\s*(?:0\d|(?:\d+(?:\.\d*)?|\.\d+)[eE][+-]?\d+$)/.test(s));
    if (risk || /^-?(?:\d+(?:\.\d*)?|\.\d+)$/.test(s) && s.replace(/[-.]/g,'').length>15) s="'"+s;
    return /[",\r\n]/.test(s) ? '"'+s.replace(/"/g,'""')+'"' : s;
  }

  // Optional columns control order and visibility in both formats. JSON keeps
  // exact types and absent properties. Explicitly write the keys in the chosen
  // order even when a field is named with a decimal integer.
  function encode({format,meta={},rows,columns}) {
    assert(format==='json'||format==='csv','Choose JSON or CSV.');
    assert(Array.isArray(rows) && rows.length<=limits.maxRows,'Invalid export rows or row limit exceeded.');
    assert(record(meta),'Expected a metadata object.');
    const inspect = budget(), csv = format==='csv', fields = new Set();
    inspect(meta);
    function field(name) {
      assert(typeof name==='string' && name.trim() && name.length<=1024,'Invalid CSV column name.');
      fields.add(name);
      assert(fields.size<=limits.maxColumns,'Too many CSV columns.');
    }
    if (columns!==undefined) {
      assert(Array.isArray(columns) && columns.length && columns.length<=limits.maxColumns,'Invalid export columns.');
      for (const k of columns) field(k);
      assert(fields.size===columns.length,'Duplicate export column.');
    }
    for (const row of rows) {
      inspect(row);
      if (csv && columns===undefined) for (const key of Object.keys(row)) field(key);
    }
    const parts=[];
    let buffer='', size=0;
    function flush() {
      const chunk = utf8.encode(buffer);
      size += chunk.byteLength;
      assert(size<=limits.maxBytes,bytesError);
      parts.push(chunk);
      buffer='';
    }
    function append(s) {
      assert(s.length<=limits.maxBytes-size-buffer.length,bytesError);
      buffer += s;
      if (buffer.length>=65536) flush();
    }
    if (csv) {
      assert(fields.size*rows.length<=limits.maxCells,'Too many CSV cells. Select a smaller range.');
      const names=[...fields];
      if (names.length) append(names.map(csvCell).join(',')+'\r\n');
      for (const row of rows) {
        append(names.map(k=>Object.hasOwn(row,k) ? csvCell(row[k]) : '').join(',')+'\r\n');
      }
    } else {
      append('{"metadata":'+stringify(meta)+',"rows":[');
      for (let i=0; i<rows.length; ++i) {
        const row=rows[i];
        if(columns===undefined)append((i?',':'')+stringify(row));
        else {
          append(i?',{':'{');
          let comma='';
          for(const key of fields)if(Object.hasOwn(row,key)){
            append(comma+stringify(key)+':'+stringify(row[key]));comma=',';
          }
          append('}');
        }
      }
      append(']}');
    }
    if (buffer) flush();
    return new Blob(parts,{type:(csv?'text/csv':'application/json')+';charset=utf-8'});
  }

  function check(signal) {
    if (signal?.aborted) throw new DOMException('Export cancelled.','AbortError');
  }
  // Abort promptly even if the page source is slow. The caller should also
  // pass this signal to its fetch so a cancelled network request can stop.
  async function nextPage(page,signal,offset,limit) {
    if (!signal) return page(offset,limit);
    let stop;
    const cancel = new Promise((_,reject)=>{
      stop=()=>reject(new DOMException('Export cancelled.','AbortError'));
      signal.addEventListener('abort',stop,{once:true});
    });
    try {
      return await Promise.race([cancel,Promise.resolve().then(()=>{
        check(signal);
        return page(offset,limit);
      })]);
    } finally {
      signal.removeEventListener('abort',stop);
    }
  }

  async function readPages({page,signal,maxRows=limits.maxRows,onProgress}) {
    assert(typeof page==='function','Missing export page reader.');
    assert(index(maxRows) && maxRows<=limits.maxRows,'Invalid export row limit.');
    assert(onProgress===undefined || typeof onProgress==='function','Invalid export progress handler.');
    const rows=[], inspect=budget();
    let total;
    do {
      check(signal);
      // A previous chunk may have used the entire allowance. Ask for one
      // row to distinguish another empty chunk from an oversized export.
      const limit = Math.max(1,Math.min(limits.pageSize,(total??maxRows)-rows.length));
      const data = await nextPage(page,signal,rows.length,limit);
      check(signal);
      assert(record(data) && index(data.total) && Array.isArray(data.rows),'Invalid export page or total.');
      assert(total===undefined || data.total===total,'The export row count changed. Start again.');
      total=data.total;
      assert(total<=maxRows,'Export row limit exceeded. Select a smaller range.');
      assert(data.rows.length<=limit && rows.length+data.rows.length<=total,'Export page exceeds its limit or total.');
      assert(data.rows.length || rows.length===total,'Incomplete export page. Start again.');
      for (const row of data.rows) {
        inspect(row);
        rows.push(row);
      }
      onProgress?.(rows.length,total);
      check(signal);
    } while (rows.length<total);
    return rows;
  }
  host.GatewayTableExport = Object.freeze({coverage,encode,readPages,limits});
})(typeof window==='undefined' ? globalThis : window);
