{
  description = "Base16 theme switcher with hot-reload";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
    in
    {
      lib.librewolfWithLiveTheme = { pkgs, package ? pkgs.librewolf }:
        import ./nix/librewolf.nix {
          inherit pkgs package;
          base16changer = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
        };

      packages = forAllSystems (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          default = pkgs.buildGoModule {
            pname = "base16changer";
            version = "0.1.0";
            src = ./.;
            vendorHash = "sha256-X7tnknsKwkYmWMHZUyQgEE/Ez/boQdfIEvwLcg0JmUI=";

            nativeBuildInputs = [ pkgs.makeWrapper pkgs.zip ];

            postInstall = ''
              wrapProgram $out/bin/base16changer \
                --prefix PATH : ${pkgs.lib.makeBinPath [ pkgs.sassc ]}
              mkdir -p "$out/share/base16changer/firefox" "$out/lib/mozilla/native-messaging-hosts"
              cp tools/firefox-extension/{manifest.json,background.js,browser.sys.mjs,loader.cfg} "$out/share/base16changer/firefox/"
              (cd tools/firefox-extension && zip -q "$out/share/base16changer/firefox/base16-accent.xpi" manifest.json background.js)
              makeWrapper "$out/bin/base16changer" "$out/bin/base16-browser-host" --add-flags -browser-host
              cat > "$out/lib/mozilla/native-messaging-hosts/base16accent.json" <<EOF
              {"name":"base16accent","description":"This machine's live Base16 palette","path":"$out/bin/base16-browser-host","type":"stdio","allowed_extensions":["base16-accent@base16changer.local"]}
              EOF
            '';

            meta = {
              description = "Base16 theme switcher with hot-reload for labwc, kitty, fuzzel, GTK";
              mainProgram = "base16changer";
            };
          };
        });

      devShells = forAllSystems (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          default = pkgs.mkShell {
            buildInputs = with pkgs; [
              go
              gopls
            ];
          };
        });
    };
}
