{
  lib,
  buildGo127Module,
}:
buildGo127Module {
  pname = "romharbor";
  version = "0-unstable";
  src = lib.cleanSource ../.;
  vendorHash = "sha256-h8RllvxqK/Hr3W/ULYhIe999NYtHovKncltX5s+/d9s=";
  subPackages = [
    "cmd/migrate"
    "cmd/web"
    "cmd/worker"
  ];
  env.CGO_ENABLED = "1";

  checkPhase = ''
    runHook preCheck
    go test ./...
    runHook postCheck
  '';

  postInstall = ''
    mv "$out/bin/migrate" "$out/bin/romharbor-migrate"
    mv "$out/bin/web" "$out/bin/romharbor"
    mv "$out/bin/worker" "$out/bin/romharbor-worker"
  '';

  meta = {
    description = "Self-hosted ROM catalog and download service";
    homepage = "https://github.com/glats/romharbor";
    license = lib.licenses.mit;
    mainProgram = "romharbor";
    platforms = [
      "x86_64-linux"
      "aarch64-linux"
    ];
  };
}
