# rios-sim/cmd/rios-gui — Wails v2 + React Desktop GUI Guidelines

Inherits root `AGENTS.md` and `rios-sim/AGENTS.md`.

## 1. Architecture & Theme Rules

- **Thin shell only**: Go files in `cmd/rios-gui/` (`api_*.go`, `main.go`) are thin Wails bindings delegating all domain logic to `rios-sim/app/*`. Do not duplicate solver, account, or bootstrap logic here.
- **Pluggable theme tokens**: All UI styling under `frontend/src/` must use semantic `--rios-*` CSS tokens defined in `frontend/src/theme/` (`ThemeProvider`, `tokens.css`, `themes.ts`). Zero hard-coded color values in feature pages or shared components.
- **Windows subprocess hygiene**: Background child processes spawned on Windows must use the `HideWindow` / `CREATE_NO_WINDOW` helper in `rios-sim/app/runtimeenv/cmd_windows.go` to prevent flashing console windows.

## 2. Standard Verification Commands

```powershell
# Frontend typecheck & production bundle
cd rios-sim\cmd\rios-gui\frontend
npx tsc --noEmit
npm run build

# Go bindings & app tests
cd ..\..
go test -count=1 ./app/... ./cmd/rios-gui/...

# Full Wails desktop binary (when packaging)
cd cmd\rios-gui
wails build
```
