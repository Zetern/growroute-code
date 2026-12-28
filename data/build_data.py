#!/usr/bin/env python3
"""Build data/recipes.json and data/items.json (see SPEC.md, "data/ files").

Run:  python3 -I data/build_data.py [downloads_dir]     (default /home/claude/dl)
The inputs are third-party text files and are only ever read as data.
"""
import json
import re
import sys
from pathlib import Path

OUT = Path(__file__).resolve().parent
DL = Path(sys.argv[1] if len(sys.argv) > 1 else "/home/claude/dl")
WIKI = DL / "gt_splice/data/wiki_recipes.txt"
IDB = DL / "GrowtopiaItemDatabase"
LEGACY = [DL / "gt_splice/data/legacy_splicables.txt",
          IDB / "GrowtopiaItemDatabase/RecipeData/Splicables.txt"]
CORE = [IDB / "GrowtopiaItemDatabase/CoreData.txt", IDB / "CoreData.txt"]  # later (newer) wins
MAXDROP = IDB / "GrowtopiaItemDatabase/Data/TreeFruitMaxDrop.txt"

# CoreData name -> name used today (same item id)
RENAME = {
    "Tangram Block A": "Tangram Block",
    "Card Block - Spade": "Card Block",
    "Number Block 0": "Number Block",
    "Number 0": "Number",
    "Superpower - Heat Vision": "Fire Superpower Card",
    "Superpower - Ice Shards": "Ice Superpower Card",
    "Superpower - Super Strength": "Muscle Superpower Card",
    "Superpower - Shocking Fist": "Lightning Superpower Card",
}
SKIP = {"legendary wizard"}  # not a real splice
# Used in a splice as the item itself, not as "<name> Seed".
ITEM_INGREDIENTS = {"Magic Egg"}
# These sit in a seed slot (odd id) but are items of their own, with no "<name> Seed".
ODD_ID_ITEMS = {611: "Magic Egg", 2035: "Starseed", 2037: "Galactic Starseed", 4455: "Mutated Seed"}
NO_RARITY = 999  # CoreData's marker for "this item has no rarity"
NOTES = {  # the wiki dump has its notes in Thai
    "ต้องมีหัวใจ Growch ขนาด 6": "Requires Growch heart size 6.",
    "สุ่ม 1 ใน 10 ชุดซูเปอร์ฮีโร่": "Random: gives 1 of 10 superhero outfit pieces.",
}
# Wearables that CoreData does not have, judged by name (wearables can't be broken for seeds).
WEARABLE_BY_NAME = {
    "Axolotl Hoodie", "Backwards Ballcap", "Big Goofy Teeth", "Buzz Cut Hair", "Curly Hair",
    "Dotted Dress", "Growsaber", "Long Full Bangs", "Neat Bun Hair", "Party Polka Shirt",
    "Tank Top", "Undercut Hair", "Wizard Hats",
}
OBTAIN = {
    "In a Cave-blasted world.": ["Aqua Cave Crystal", "Cave Dirt", "Dark Cave Background"],
    "In a Desert-blasted world.": ["Boulder", "Obelisk", "Sandstone Wall"],
    "In a Desert-blasted or Beach-blasted world.": ["Sand"],
    "In a newly-created world.": ["Cave Background", "Dirt", "Lava", "Rock"],
    "From smashing an Ultra Pinata.": ["Churro Block"],
    "Its seed is obtained from a Special Event. Can be obtained from Golden Treasure Hoard.": ["Crystal Block"],
    "In an Undersea-blasted or Jungle-blasted world.": ["Deep Rock", "Deep Sand"],
    "In a Treasure-blasted world.": ["Frozen Stone Cliffs"],
    "A drop from an Awkward Friendly Unicorn.": ["Happy Unicorn Block"],
    "A random drop in a world during Easter Week, or the Easter Basket Pack.": ["Magic Egg"],
    "In a Mars-blasted world.": ["Mars Rock", "Martian Soil"],
    "In a Beach-blasted or Undersea-blasted world.": ["Ocean Rock"],
    "In a Starship-blasted world.": ["Starship Floor Tile", "Starship Wall"],
    "In a Harvest Moon-blasted world.": ["Weeping Willow Branch", "Weeping Willow Foliage"],
}


def lines(path):
    return path.read_text(encoding="utf-8-sig", errors="replace").splitlines()


def read_core():
    core = {}
    for path in CORE:
        for line in lines(path):
            f = line.split("|")
            if len(f) == 10 and f[0].isdigit():
                core[int(f[0])] = f
    return core


def base_name(core, item_id):
    """Current base-item name for an item id or for its seed id."""
    if item_id in ODD_ID_ITEMS:
        return ODD_ID_ITEMS[item_id]
    name = core[item_id - item_id % 2][1].strip()
    return RENAME.get(name, name)


def read_wiki():
    out = []
    for line in lines(WIKI):
        f = [x.strip() for x in line.split("|")]
        if len(f) < 3 or line.startswith("#"):
            continue
        note = f[3] if len(f) > 3 else ""
        out.append((f[0], f[1], f[2], NOTES.get(note, note), "wiki"))
    return out


def read_legacy(core):
    """The ids are authoritative: the comment lines have typos and shortened names."""
    out = {}
    for path in LEGACY:
        for line in lines(path):
            m = re.match(r"(\d+)\|(\d+)\|(\d+)", line)
            if m:
                r, a, b = (base_name(core, int(x)) for x in m.groups())
                out.setdefault(r.lower(), (r, a, b, "", "older data"))
    return list(out.values())


def main():
    core = read_core()

    recipes = read_wiki()
    results = {r[0].lower() for r in recipes}
    pairs = {frozenset((r[1].lower(), r[2].lower())) for r in recipes}
    for r in read_legacy(core):
        pair = frozenset((r[1].lower(), r[2].lower()))
        if r[0].lower() in results or r[0].lower() in SKIP or pair in pairs:
            continue
        results.add(r[0].lower())
        pairs.add(pair)
        recipes.append(r)

    max_drop = {}
    for line in lines(MAXDROP):
        m = re.match(r"(\d+)\|(\d+)", line)
        if m:
            max_drop[int(m[1])] = int(m[2])

    items = {}
    for i in sorted(core):
        if i == 0 or (i % 2 and i not in ODD_ID_ITEMS):
            continue
        name, f = base_name(core, i), core[i]
        if name.lower() in items:  # same name twice: keep the lowest id
            continue
        rarity = int(f[2])
        items[name.lower()] = {
            "name": name, "id": i, "rarity": None if rarity == NO_RARITY else rarity,
            "clothing": f[4] == "Clothing" or f[9] != "None",
            "max_drop": max_drop.get(i, 4), "obtain": "",
        }

    wearable_groups = {}  # "Super Cape" -> True when every "Super Cape - <colour>" is clothing
    for it in items.values():
        if " - " in it["name"]:
            group = it["name"].rsplit(" - ", 1)[0].lower()
            wearable_groups[group] = wearable_groups.get(group, True) and it["clothing"]

    def ensure(name):
        return items.setdefault(name.lower(), {
            "name": name, "id": None, "rarity": None,
            "clothing": name in WEARABLE_BY_NAME or wearable_groups.get(name.lower(), False),
            "max_drop": 4, "obtain": ""})

    for r in recipes:
        for n in r[:3]:
            ensure(n)
    for text, names in OBTAIN.items():
        for n in names:
            ensure(n)["obtain"] = text

    changed = True  # missing rarity of a wiki splice = sum of its ingredients
    while changed:
        changed = False
        for res, a, b, _, source in recipes:
            it, ra, rb = items[res.lower()], items[a.lower()]["rarity"], items[b.lower()]["rarity"]
            if source == "wiki" and it["rarity"] is None and ra is not None and rb is not None:
                it["rarity"] = ra + rb
                changed = True

    rec = [{"result": items[r.lower()]["name"], "a": items[a.lower()]["name"], "b": items[b.lower()]["name"],
            "a_is_seed": a not in ITEM_INGREDIENTS, "b_is_seed": b not in ITEM_INGREDIENTS,
            "note": note, "source": source} for r, a, b, note, source in recipes]
    rec.sort(key=lambda r: r["result"].lower())
    rows = sorted(items.values(), key=lambda i: i["name"].lower())
    for name, data in (("recipes.json", rec), ("items.json", rows)):
        body = ",\n".join(json.dumps(d, ensure_ascii=False) for d in data)
        (OUT / name).write_text("[\n" + body + "\n]\n", encoding="utf-8")
    print(f"{len(rec)} recipes, {len(rows)} items")


if __name__ == "__main__":
    main()
