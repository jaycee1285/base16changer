{ pkgs, base16changer, package ? pkgs.librewolf }:
let
  scripts = "${base16changer}/share/base16changer/firefox";
  loader = pkgs.writeText "base16-live-loader.cfg" (
    builtins.replaceStrings [ "@SCRIPT_DIR@" "@BIN@" ]
      [ scripts "${base16changer}/bin/base16changer" ]
      (builtins.readFile ../tools/firefox-extension/loader.cfg)
  );
  # LibreWolf includes this setting in its own cfg. Compose its preferences,
  # replacing only the sandbox setting needed by this installed chrome loader.
  unsandbox = file: pkgs.runCommand "base16-librewolf-prefs.cfg" { } ''
    substitute ${file} "$out" \
      --replace-warn 'pref("general.config.sandbox_enabled", true);' 'pref("general.config.sandbox_enabled", false);'
  '';
in
package.override (old: {
  extraAutoConfig = (old.extraAutoConfig or "") + ''
    pref("general.config.sandbox_enabled", false);
  '';
  extraPrefsFiles = map unsandbox (old.extraPrefsFiles or [ ]) ++ [ loader ];
  nativeMessagingHosts = (old.nativeMessagingHosts or [ ]) ++ [ base16changer ];
})
