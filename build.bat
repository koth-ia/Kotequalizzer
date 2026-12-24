@echo off
rem Gera o Kotequalizzer.exe nesta pasta.
go build -trimpath -ldflags "-H windowsgui -s -w" -o Kotequalizzer.exe .
if errorlevel 1 (echo Falhou. && pause && exit /b 1)
echo Pronto: Kotequalizzer.exe
pause
