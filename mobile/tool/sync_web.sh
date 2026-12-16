#!/bin/sh
# Copy the web client (single source in host/web) into the app before building.
cd "$(dirname "$0")/.." && rm -rf assets/web && cp -r ../host/web assets/web && touch assets/web/.gitkeep && echo "copied host/web -> mobile/assets/web"
