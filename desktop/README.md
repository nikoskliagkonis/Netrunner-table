# Netrunner Τραπέζι — Windows .exe

Launcher: σερβίρει την εφαρμογή τοπικά και την ανοίγει σε παράθυρο Edge/Chrome (app mode).
Κατεβάζει αυτόματα την τελευταία έκδοση από το GitHub Pages όταν υπάρχει σύνδεση.

Build (από αυτόν τον φάκελο):

    mkdir www && cp -r ../index.html ../jszip.min.js ../manifest.webmanifest ../icons ../decks www/
    python3 mksyso.py www/icons/icon-512.png rsrc_windows_amd64.syso
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o Netrunner-Trapezi.exe .
