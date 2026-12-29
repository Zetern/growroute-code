# GrowRoute

Type a Growtopia item and GrowRoute shows the cheapest way to get it right now: buy it, or splice it from cheaper seeds.

## Start it

1. Put `GrowRoute.exe` anywhere you like and double-click it. There is nothing to install.
2. Windows may say "Windows protected your PC", because the program is not signed. If you trust where you got it, choose **More info**, then **Run anyway**.
3. The first start loads the prices. After that it opens with the saved prices and updates them every 30 minutes while it is open.

It needs 64-bit Windows 10 or 11. The window uses Microsoft's WebView2, which Windows 11 and most Windows 10 PCs already have. Without it, GrowRoute opens in your browser instead.

## Find a world that sells it

Open an item and press the **Find worlds** button. You get the worlds named in recent Discord ads, cheapest first, as collected by Tradetopia. The ads are at least an hour old and sellers do not always keep to their price, so check it in the world. Click a world to copy its name. No Discord account is needed.

## Good to know

- Prices are what players **ask** for in trade posts, so a real deal can cost more or less. A "rough price" label means there are few or old offers.
- Splicing results are averages. A tree can give you fewer blocks than expected.
- GrowRoute never asks for your Growtopia login. It only looks at the game window. One setting, off by default, lets it type a world name for you; the game's rules forbid macros, so using that can get you banned.

## Where it keeps things

Saved prices, settings and a log are in `%LOCALAPPDATA%\GrowRoute`. To remove GrowRoute, delete that folder and the `.exe`.

## Credits

- Prices: [Tradetopia](https://www.tradetopia.net/)
- Recipes, item details and item pictures: [Growtopia Wiki](https://growtopiawiki.com/) and its contributors
- Some older recipes and item details: [GrowtopiaItemDatabase](https://github.com/iRestartz/GrowtopiaItemDatabase) by Nenkai ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)), adapted.
- Window: [go-webview2](https://github.com/jchv/go-webview2) (MIT, modified; see `vendor_src/go-webview2/GROWROUTE_CHANGES.txt`), Microsoft WebView2 loader

GrowRoute is an unofficial fan tool. It is not made or endorsed by Ubisoft. Growtopia is a trademark of its owner.

## Build it yourself

With Go installed, run `./build.sh`. The result is `build/GrowRoute.exe`.

## Release a new version

In PowerShell: `.\release.ps1 1.4.0 "What is new"`. It tests, builds and sends the new version to GitHub, and everyone gets a pop-up.
