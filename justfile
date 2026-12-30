# Run static checks via hk
check:
    hk -q check --all

# Auto-fix formatting and lint issues via hk
fix:
    hk -q fix --all

# Run all unit tests
test:
    go test -v ./...

# Build binary for local OS/arch
build:
    go build -o dist/body ./cmd/body

# Build static android/arm64 binary for Android Termux
build-android:
    CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/body-android-arm64 ./cmd/body

# Run server locally
run:
    go run ./cmd/body

# Deploy arm64 binary to Android via scp (override HOST if needed)
deploy HOST="android": build-android
    scp dist/body-android-arm64 {{HOST}}:~/bin/body
