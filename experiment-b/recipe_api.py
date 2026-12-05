"""Shared typed recipe API used by the Gateway node worker and the offline test harness."""
import json
from collections import OrderedDict
from pathlib import Path
from urllib.parse import urlsplit, parse_qs
from engine import Engine, ID
import sources

HERE = Path(__file__).resolve().parent
PAGE = 25

def respond(status, body, filename=None):
    return status, body, filename

def fields(schema):
    return [{"name":k,"type":v} for k,v in schema.items()]


def preview(value, field_type):
    if isinstance(value,list):
        return f"[{len(value)} rows]"
    # A bottle scalar can be a complete Bitcoin record or a byte range.
    # The workbench pages its fields and bytes locally. Truncating the scalar
    # here would break the record and silently change the bytes being viewed.
    if field_type != "scalar" and isinstance(value,str) and len(value) > 256:
        if field_type == "text":
            return value[:256] + f"… ({len(value):,} characters total)"
        return value[:256] + f"… ({len(value)//2:,} bytes total)"
    if type(value) is int and abs(value) > 2**53-1:
        return str(value)
    return value


def page(result, offset):
    if offset < 0 or offset > len(result.rows):
        raise ValueError("Offset outside the result")
    schema = result.schema
    rows = [{k:preview(r[k], typ) for k,typ in schema.items()} for r in result.rows[offset:offset+PAGE]]
    evidence = {"paste":"Pasted bytes · no selected-chain authority",
                "retained":"Retained bytes · pinned body digest and archived selected-header snapshot",
                "gateway":"Gateway node · block integrity checked against the selected Bitcoin header"}
    if any(a.get("evidence") == "gateway-shipped-block-hash" for a in result.anchors):
        evidence["gateway"] = "Gateway node · block integrity checked against an expected hash. Source receipts identify shipped hashes and selected headers."
    return {"run_id": result.id, "kind":result.kind, "status":"complete", "count":len(result.rows),
            "schema":fields(result.schema), "rows":rows, "offset":offset, "page_size":PAGE,
            "anchors":[{**a,"hash":a["block_hash"]} for a in result.anchors],
            "evidence":evidence[result.anchors[0]["kind"]],
            "source_receipts":result.payload.get("source_receipts",[]),
            "checks":result.payload["checks"],"metrics":result.metrics}



class RecipeAPI:
    def __init__(self, profile, provider=sources):
        self.engine = Engine(profile, provider)
        self.results = OrderedDict()
        self.provider = provider

    def catalog(self):
        if self.provider is sources:
            return {"blocks":sources.catalog(), "live":False}
        status = self.provider.status()
        return {"blocks":status.get("blocks") or [], "live":bool(status.get("network_enabled")), "node":status}

    def handle(self, method, path, body, *, progress=None):
        url = urlsplit(path)
        post = method == "POST"
        api, cache = self.engine, self.results
        if not post:
            if url.path == "/api/catalog":
                return respond(200,{**self.catalog(), "producers":api.producers()})
            if url.path == "/api/tutorials":
                tutorials = []
                for filename, group in (("core.json","Foundations and indexes"),
                                        ("advanced.json","Sats and protocol indexes"),
                                        ("stateful.json","Stateful indexes")):
                    entries = json.loads((HERE/"tutorials"/filename).read_text(encoding="utf-8"))
                    tutorials.extend({**entry, "group":group} for entry in entries)
                return respond(200,{"tutorials":tutorials})
            if url.path.startswith("/api/cell/"):
                key = url.path.removeprefix("/api/cell/")
                if key not in cache:
                    return respond(404,{"error":"Run is no longer in the preview cache"})
                params = parse_qs(url.query)
                result = cache[key]
                row = int(params.get("row",["-1"])[0])
                field = params.get("field",[""])[0]
                offset = int(params.get("offset",["0"])[0])
                if not 0 <= row < len(result.rows) or not result.schema.get(field,"").startswith("list<"):
                    raise ValueError("Choose a list field in an existing result row")
                items = result.rows[row][field]
                if not 0 <= offset <= len(items):
                    raise ValueError("Offset outside the list")
                return respond(200,{"offset":offset,"count":len(items),"items":items[offset:offset+PAGE]})
            if url.path.startswith("/api/export/"):
                key = url.path.removeprefix("/api/export/")
                if key not in cache:
                    return respond(404,{"error":"Run is no longer in the preview cache"})
                return respond(200, cache[key].payload, filename=f"{key}.json")
            if url.path.startswith("/api/result/"):
                key = url.path.removeprefix("/api/result/")
                if key not in cache:
                    return respond(404,{"error":"Run is no longer in the preview cache"})
                return respond(200,page(cache[key],int(parse_qs(url.query).get("offset",["0"])[0])))
            return respond(404,{"error":"Unknown route"})
        if url.path == "/api/save":
            key = body.get("run_id")
            if not isinstance(key,str) or not ID.fullmatch(key) or key not in cache:
                raise ValueError("Run this recipe again before saving")
            return respond(200,{"producer":api.save(cache[key],body.get("name"))})
        recipe,source = body.get("recipe"),body.get("source")
        if url.path == "/api/validate":
            _,_,kind,schemas = api.plan(recipe,source)
            return respond(200,{"valid":True,"kind":kind,"schema":fields(schemas[-1]),
                             "message":f"Valid recipe · {kind}. Run to check the selected bytes."})
        if url.path == "/api/run":
            result = api.run(recipe,source,progress=progress)
            cache[result.id] = result
            cache.move_to_end(result.id)
            if len(cache) > 4:
                cache.popitem(last=False)
            return respond(200,page(result,0))
        return respond(404,{"error":"Unknown route"})
