# Runtime Dockerfile for task134-irrigate (Go + embedded native frontend).
# Build with: docker buildx build --platform linux/amd64 --load -t go-task-check:amd64 .
FROM docker.m.daocloud.io/library/golang:1.26.3-bookworm AS build
WORKDIR /src
ENV GOTOOLCHAIN=local \
    GOPROXY=https://goproxy.cn,direct \
    GOSUMDB=sum.golang.google.cn \
    CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /out/irrigate .

FROM docker.m.daocloud.io/library/alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /out/irrigate /app/irrigate
ENV DB_PATH=/data/irrigate.db
EXPOSE 8080
# Default smoke-test; override CMD to serve: docker run ... /app/irrigate -addr :8080
ENTRYPOINT ["/app/irrigate"]
CMD ["--smoke-test"]
