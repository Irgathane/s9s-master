#!/usr/bin/env bash
# Build dummy Java JARs for cloud-init injection

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
JAVA_DIR="${SCRIPT_DIR}/../java-services"
OUT_DIR="${SCRIPT_DIR}/../testing-vms/jars"

mkdir -p "${OUT_DIR}"

# No host JDK needed: fall back to a container toolchain (owner decision).
JDK_IMAGE="docker.io/eclipse-temurin:21-jdk-jammy"

build_one() {
    local svc="$1"
    local class="${svc^}" # Dummy1.java / class Dummy1, jar named dummy1.jar
    if command -v javac >/dev/null 2>&1; then
        (cd "${JAVA_DIR}/${svc}" && javac "${class}.java" && jar cfe "${svc}.jar" "${class}" "${class}.class")
    else
        podman run --rm -v "${JAVA_DIR}/${svc}:/src:z" -w /src "${JDK_IMAGE}" \
            sh -c "javac ${class}.java && jar cfe ${svc}.jar ${class} ${class}.class"
    fi
    cp "${JAVA_DIR}/${svc}/${svc}.jar" "${OUT_DIR}/"
}

echo "Building dummy Java services..."

for svc in dummy1 dummy2 dummy3; do
    echo "  Building ${svc}..."
    build_one "${svc}"
    echo "    -> ${OUT_DIR}/${svc}.jar"
done

echo "All JARs built in ${OUT_DIR}"
ls -la "${OUT_DIR}"