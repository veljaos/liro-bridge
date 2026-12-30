#!/bin/bash
# Fetches the kit into the home folder and starts it:
#   curl -s http://10.0.2.2:8090/start.sh | bash
set -eu
from=${LIRO_KIT:-http://10.0.2.2:8090}
to=$HOME/liro-sitting
mkdir -p "$to"
cd "$to"
echo "Fetching the kit..."
curl -fsS -O "$from/kit.tar.gz"
curl -fsS -O "$from/kit.sha256"
sha256sum -c kit.sha256
tar -xzf kit.tar.gz
exec bash "$to/sitting.sh" </dev/tty
