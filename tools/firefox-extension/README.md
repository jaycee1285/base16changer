# Live Base16 browser palette

base16changer publishes `~/syncthing/theme-<lowercase-hostname>.json` on each apply: `theme-zed.json` on Zed, `theme-sed.json` on Sed. It uses the phone publisher's version-1 shape (name, file, mode, timestamp, writer, wallpaper and complete Base16/ANSI colors), preserving explicit accent and keeping the phone's `themes/active.json` independent. `BASE16_THEME_FILE` or `-theme-file` overrides the desktop path.

Two consumers use that one snapshot:

- Installed AutoConfig code runs `base16changer -browser-watch` and swaps generated user stylesheets in open normal/private windows. It retains Parfait layout and refreshes the custom palette, including Parfait's own surface tokens.
- The optional `base16-accent` extension runs `base16changer -browser-host` over a persistent native port, updates Firefox's Theme API and sends exact sidebar colors to Sidebery VaultAdd. The fork pulls the current palette when a sidebar opens. Existing saved custom CSS remains separate.

The browser owns its helper processes; no server or system service is required. Atomic replacement, ordinary file writes, reconnect, malformed-file retention and stdin EOF are handled. The privileged loader requires one initial restart; subsequent palette changes do not.

## Nix installation

`flake.lib.librewolfWithLiveTheme { pkgs = ...; }` composes the loader with the wrapped LibreWolf package's existing AutoConfig. It preserves LibreWolf preference files and policies, adjusts AutoConfig sandboxing for the installed code, and packages the native host. Set profile preference `base16changer.live = true` to opt in. No profile-supplied JavaScript is loaded.

The package provides:

- `share/base16changer/firefox/base16-accent.xpi` — install by hand in LibreWolf.
- `lib/mozilla/native-messaging-hosts/base16accent.json` — declare through Home Manager or nativeMessagingHosts.
- Installed loader/module under `share/base16changer/firefox/`.

The companion config now installs the packaged bridge and the accepted local Sidebery XPI through ExtensionSettings. Manual installation is optional when using that config.

A stale user-level native host can override the packaged registration. The companion config change replaces the old broken registration. Allow the bridge and Sidebery in private windows if you want their extension features there; the chrome loader itself also handles private windows.

The companion config's flake input must point to the updated base16changer source/package before using its new `lib` output. Update that input after publishing, or use a local path input while developing. No release was published by the prototype.

## Manual extension/host installation

Build the updated CLI and put it on PATH, install `base16-accent.xpi`, and register `native-host/base16accent.json` under LibreWolf's native-messaging-hosts. Its path assumes this checkout is `~/repos/base16changer`; adjust it for other locations. The host script must be executable. `BASE16CHANGER_BIN` can select a particular compiled CLI. This installs the Theme API/Sidebery bridge; the privileged chrome loader additionally needs the composed application package.

Rebuild the extension with `scripts/build-firefox-extension.sh`. Only manifest.json and background.js go in the XPI. The privileged module is separately installed by Nix.

## Development

`-browser-only -path <scheme.yaml> -theme-file <test.json>` emits browser outputs and a snapshot without touching other desktop targets. Use an isolated HOME as the legacy browser CSS/accent outputs still live under that home. `-dry-run` performs no writes. `-browser-watch` emits newline-delimited browser payloads; `-browser-host` emits native-messaging frames. Both require stdin to stay open and exit on EOF.

`base16changer.diagnostics = true` writes rendered window samples to the test profile's `base16-live-status.json`. This is opt-in and off for normal profiles. The standalone browser-theme proof includes the launcher, automated smoke and separate test-only Sidebery probe.

## Source patterns

The user stylesheet swap follows [Omafire](https://github.com/anthonyhab/omafire)'s MIT live palette approach. Native port streaming follows [VannRR's MIT bridge](https://github.com/VannRR/omarchy-firefox-theme), without its Material palette generation. Colors continue to come from base16changer's own resolved scheme and contrast rules.
