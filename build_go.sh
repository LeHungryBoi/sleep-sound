#!/bin/bash
echo "Building sleep-sound..."
mkdir -p build || exit 1
go build -o build/sleep-sound || {
    echo "Build failed!"
    exit 1
}
cp -R music build/ || {
    echo "Unable to copy music files into build/"
    exit 1
}
echo "Build successful!"
echo "Run with: ./build/sleep-sound [options]"
