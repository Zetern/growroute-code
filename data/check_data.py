#!/usr/bin/env python3
"""Validate data/recipes.json and data/items.json. Exit code 1 on any error.

Run:  python3 -I data/check_data.py
"""
import json
import sys
from collections import Counter, defaultdict
from pathlib import Path

HERE = Path(__file__).resolve().parent
rec = json.loads((HERE / "recipes.json").read_text(encoding="utf-8"))
items = json.loads((HERE / "items.json").read_text(encoding="utf-8"))
errors, warnings = [], []


def err(cond, msg):
    if not cond:
        errors.append(msg)


# schema
nul = type(None)
R = {"result": (str,), "a": (str,), "b": (str,), "a_is_seed": (bool,), "b_is_seed": (bool,), "note": (str,), "source": (str,)}
I = {"name": (str,), "id": (int, nul), "rarity": (int, nul), "clothing": (bool,), "max_drop": (int,), "obtain": (str,)}
for rows, schema, label in ((rec, R, "recipe"), (items, I, "item")):
    for row in rows:
        err(set(row) == set(schema), f"{label} keys: {row}")
        for k, types in schema.items():
            err(type(row.get(k)) in types, f"{label} type of {k}: {row}")
        for v in row.values():
            if isinstance(v, str):
                err(v == v.strip() and v.isprintable() and all(ord(c) < 0x250 or c in "\u2019\u2122" for c in v),
                    f"{label} odd text: {row}")
for r in rec:
    err(r["source"] in ("wiki", "older data"), f"source: {r}")
    for s in "ab":
        err(r[s + "_is_seed"] == (r[s] != "Magic Egg"), f"is_seed: {r}")

# items
by = {i["name"]: i for i in items}
for what, c in (("name", Counter(i["name"].lower() for i in items)),
                ("id", Counter(i["id"] for i in items if i["id"] is not None))):
    err(all(n == 1 for n in c.values()), f"duplicate item {what}: {[k for k, n in c.items() if n > 1]}")
for i in items:
    err(i["id"] is None or i["id"] % 2 == 0 or i["id"] in (611, 2035, 2037, 4455), f"seed listed as item: {i}")
    err(not i["name"].endswith(" Seed") or i["name"] in ("Ancient Plant Seed", "Mutated Seed"), f"seed listed as item: {i}")
    err(i["max_drop"] >= 1 and (i["rarity"] is None or 0 <= i["rarity"] < 999), f"range: {i}")

# recipes
for r in rec:
    for k in ("result", "a", "b"):
        err(r[k] in by, f"{k} not in items.json: {r}")
c = Counter(r["result"].lower() for r in rec)
err(all(n == 1 for n in c.values()), f"duplicate results: {[k for k, n in c.items() if n > 1]}")
pairs = defaultdict(list)
for r in rec:
    pairs[tuple(sorted((r["a"], r["b"])))].append(r)
for p, rs in pairs.items():
    if len(rs) > 1:
        if all(r["note"].startswith("Random:") for r in rs):
            warnings.append(f"random-outcome pair {p}: {[r['result'] for r in rs]}")
        else:
            err(False, f"duplicate pair {p}: {[r['result'] for r in rs]}")

# loops: strongly connected components of result -> ingredients
g = {r["result"]: (r["a"], r["b"]) for r in rec}


def reach(start):
    seen, todo = set(), list(g.get(start, ()))
    while todo:
        n = todo.pop()
        if n not in seen:
            seen.add(n)
            todo.extend(g.get(n, ()))
    return seen


reached = {n: reach(n) for n in g}
loops = {frozenset(m for m in reached[n] if n in reached.get(m, ())) for n in g if n in reached[n]}

# known truths
truth = {"Door": {"Dirt", "Cave Background"}, "Chandelier": {"Golden Block", "Fireplace"},
         "Pepper Tree": {"Palm Tree", "Apple"}, "Acid": {"Cactus", "Plumbing"}}
for n, want in truth.items():
    err(set(g.get(n, ())) == want, f"{n} should be {want}, is {g.get(n)}")
err("Legendary Wizard" not in g, "Legendary Wizard must be skipped")
if "Laser Grid" in g:
    err(False, f"Laser Grid has a splice: {g['Laser Grid']}")
for n, k, v in (("Acid", "rarity", 35), ("Chandelier", "rarity", 87), ("Acid", "id", 726), ("Afro", "id", 72),
                ("Cave Background", "id", 14), ("Golden Block", "id", 260), ("Fireplace", "id", 286)):
    err(by.get(n, {}).get(k) == v, f"{n} {k} should be {v}, is {by.get(n, {}).get(k)}")

# information
bad_sum = []
for r in rec:
    x, a, b = (by[r[k]]["rarity"] for k in ("result", "a", "b"))
    if None not in (x, a, b) and x != a + b:
        bad_sum.append(f"{r['result']} {x} != {r['a']} {a} + {r['b']} {b} ({r['source']})")
used = {r[k] for r in rec for k in "ab"}
print("recipes:", len(rec), dict(Counter(r["source"] for r in rec)))
print("items:", len(items), "| clothing:", sum(i["clothing"] for i in items), "| with obtain:", sum(bool(i["obtain"]) for i in items))
unknown = [i["name"] for i in items if i["id"] is None]
print(f"unknown id ({len(unknown)}):", ", ".join(unknown))
print("recipe items without rarity:", [n for n in sorted(used | set(g)) if by[n]["rarity"] is None])
print("ingredients with no recipe and no obtain text:", sorted(n for n in used if n not in g and not by[n]["obtain"]))
print(f"loops ({len(loops)}):", *(["  " + " > ".join(sorted(l)) for l in loops] or ["none"]), sep="\n")
print(f"rarity is not the ingredient sum ({len(bad_sum)}):", *("  " + s for s in bad_sum), sep="\n")
for w in warnings:
    print("WARNING", w)
for e in errors:
    print("ERROR", e)
print("OK" if not errors else f"{len(errors)} errors")
sys.exit(bool(errors))
