{
  description = "nju-connect: Nanjing University campus VPN client with local SOCKS5 proxy";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs = { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "x86_64-darwin"
        "aarch64-darwin"
      ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
      version = "1.2.0";

      mkPackage = pkgs:
        let
          inherit (pkgs) lib stdenv;
          hasDesktop = builtins.pathExists (self + "/cmd/nju-connect-desktop");
        in
        pkgs.buildGoModule {
          pname = "nju-connect";
          inherit version;
          src = self;

          vendorHash = "sha256-21YT85d3o4cb4h3bDUurVLvJUzfVjrBFol9xtDXc7lg=";

          env.CGO_ENABLED = 0;

          subPackages =
            [ "cmd/nju-connect" ]
            ++ lib.optional hasDesktop "cmd/nju-connect-desktop";

          ldflags = [
            "-s"
            "-w"
            "-X main.version=${version}"
          ];

          doCheck = false;

          postInstall = lib.optionalString stdenv.hostPlatform.isLinux ''
            install -Dm644 packaging/linux/nju-connect.desktop \
              "$out/share/applications/nju-connect.desktop"
            install -Dm644 packaging/linux/nju-connect.svg \
              "$out/share/icons/hicolor/scalable/apps/nju-connect.svg"
            install -Dm644 packaging/linux/nju-connect.service \
              "$out/lib/systemd/user/nju-connect.service"
            substituteInPlace "$out/lib/systemd/user/nju-connect.service" \
              --replace-fail "/usr/bin/nju-connect" "$out/bin/nju-connect"
          '';

          meta = with lib; {
            description = "Nanjing University campus VPN client with local SOCKS5 proxy";
            homepage = "https://soundadam.com/projects/nju-connect/";
            license = licenses.agpl3Plus;
            mainProgram = "nju-connect";
            platforms = systems;
          };
        };
    in
    {
      packages = forAllSystems (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          pkg = mkPackage pkgs;
        in
        {
          nju-connect = pkg;
          default = pkg;
        });

      apps = forAllSystems (system:
        let
          pkg = self.packages.${system}.default;
        in
        {
          default = {
            type = "app";
            program = "${pkg}/bin/nju-connect";
          };
          nju-connect = {
            type = "app";
            program = "${pkg}/bin/nju-connect";
          };
          desktop = {
            type = "app";
            program = "${pkg}/bin/nju-connect-desktop";
          };
        });

      overlays.default = final: _prev: {
        nju-connect = mkPackage final;
      };

      homeManagerModules = rec {
        nju-connect = { config, lib, pkgs, ... }:
          let
            cfg = config.services.nju-connect;
          in
          {
            options.services.nju-connect = {
              enable = lib.mkEnableOption "nju-connect campus VPN user service";

              package = lib.mkOption {
                type = lib.types.package;
                default = mkPackage pkgs;
                description = "The nju-connect package to run.";
              };

              configDir = lib.mkOption {
                type = lib.types.nullOr lib.types.str;
                default = null;
                example = "/home/alice/.config/nju-connect";
                description = "Optional absolute NJU_CONNECT_CONFIG_DIR override (must be mode 0700).";
              };
            };

            config = lib.mkIf cfg.enable (lib.mkMerge [
              {
                home.packages = [ cfg.package ];
              }
              (lib.optionalAttrs pkgs.stdenv.hostPlatform.isLinux {
                systemd.user.services.nju-connect = {
                  Unit = {
                    Description = "nju-connect campus VPN runtime (local SOCKS5 proxy)";
                    After = [ "network-online.target" ];
                    Wants = [ "network-online.target" ];
                  };
                  Service = {
                    Type = "simple";
                    ExecStart = "${cfg.package}/bin/nju-connect connect";
                    ExecStop = "${cfg.package}/bin/nju-connect disconnect";
                    Restart = "on-failure";
                    RestartSec = "5s";
                    UMask = "0077";
                    NoNewPrivileges = true;
                  } // lib.optionalAttrs (cfg.configDir != null) {
                    Environment = [ "NJU_CONNECT_CONFIG_DIR=${cfg.configDir}" ];
                  };
                  Install = {
                    WantedBy = [ "default.target" ];
                  };
                };
              })
              (lib.optionalAttrs pkgs.stdenv.hostPlatform.isDarwin {
                launchd.agents.nju-connect = {
                  enable = true;
                  config = {
                    ProgramArguments = [ "${cfg.package}/bin/nju-connect" "connect" ];
                    KeepAlive = { SuccessfulExit = false; };
                    RunAtLoad = true;
                  } // lib.optionalAttrs (cfg.configDir != null) {
                    EnvironmentVariables.NJU_CONNECT_CONFIG_DIR = cfg.configDir;
                  };
                };
              })
            ]);
          };
        default = nju-connect;
      };

      nixosModules = rec {
        nju-connect = { config, lib, pkgs, ... }:
          let
            cfg = config.services.nju-connect;
          in
          {
            options.services.nju-connect = {
              enable = lib.mkEnableOption "nju-connect campus VPN package and systemd user unit";

              package = lib.mkOption {
                type = lib.types.package;
                default = mkPackage pkgs;
                description = "The nju-connect package to install system-wide.";
              };
            };

            config = lib.mkIf cfg.enable {
              environment.systemPackages = [ cfg.package ];
              systemd.packages = [ cfg.package ];
            };
          };
        default = nju-connect;
      };
    };
}
