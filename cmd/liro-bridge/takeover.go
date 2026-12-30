package main

// installedFlag is what the installer starts the agent with, and nobody
// else does: `tray --installed` first ends what an older version left
// running (takeOver).
const installedFlag = "--installed"
