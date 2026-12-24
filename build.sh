#!/bin/sh
# Gera o Kotequalizzer.exe para Windows a partir de qualquer sistema.
set -e
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o Kotequalizzer.exe .
echo "Pronto: Kotequalizzer.exe"
