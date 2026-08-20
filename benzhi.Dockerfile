# Benzhi evaluation Dockerfile. Single image retains the Go toolchain and
# builds the embedded native frontend (no separate build step needed; the
# frontend is //go:embed'd into the binary). Uses template A with go.sum.
FROM golang:1.26.3

WORKDIR /app

# Go dependencies first (cache layer).
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# Pre-compile once; leaves the build cache in the image.
RUN go build ./...

# Container starts in a shell for benzhi operators to run commands.
CMD ["bash"]
