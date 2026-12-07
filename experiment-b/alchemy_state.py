"""General keyed recipe state shared by Memory, counters and first-by checks."""
import json


def compact(value):
    return json.dumps(value, separators=(",", ":"), allow_nan=False)


class KeyedState:
    def __init__(self, lookup=None):
        self.lookup = lookup
        self.values = {}
        self.changes = {}

    def load(self, keys):
        if self.lookup:
            missing = list(dict.fromkeys(k for k in keys if k not in self.values))
            for i in range(0, len(missing), 1024):
                self.values.update(self.lookup(missing[i:i+1024]))

    def put(self, key, value):
        self.values[key] = value
        if self.lookup:
            self.changes[key] = value

    def first(self, rows, name, step, *, check=False):
        # A check preserves every row. Absent keys never become a shared key.
        # Keep the original first-by namespace for existing checkpoints.
        keys = [f"first/{step}/{compact(r['_fields'][name])}" if r["_fields"].get(name) is not None
                else None for r in rows]
        self.load(k for k in keys if k is not None)
        result = []
        for key, row in zip(keys, rows):
            fresh = key is not None and not self.values.get(key)
            if fresh:
                self.put(key, True)
            if check:
                result.append(dict(row, value=fresh))
            elif fresh:
                result.append(row)
        return result
