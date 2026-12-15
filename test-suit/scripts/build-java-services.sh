#!/usr/bin/env bash
# Build dummy Java JARs for cloud-init injection

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
JAVA_DIR="${SCRIPT_DIR}/../java-services"
OUT_DIR="${SCRIPT_DIR}/../testing-vms/jars"

mkdir -p "${OUT_DIR}"

echo "Building dummy Java services..."

for svc in dummy1 dummy2 dummy3; do
    echo "  Building ${svc}..."
    cd "${JAVA_DIR}/${svc}"
    javac ${svc}.java
    jar cfe ${svc}.jar ${svc} ${svc}.class
    cp ${svc}.jar "${OUT_DIR}/"
    echo "    -> ${OUT_DIR}/${svc}.jar"
done

echo "All JARs built in ${OUT_DIR}"
ls -la "${OUT_DIR}"