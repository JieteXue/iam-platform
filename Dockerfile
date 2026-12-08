# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build
# Some networks cannot reach proxy.golang.org; pass --build-arg GOPROXY=... to
# use a mirror. The default keeps the public quickstart portable.
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/iam-server ./cmd/iam-server \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/iam-sync ./cmd/iam-sync \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/iam-seed ./cmd/iam-seed

FROM alpine:3.20
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 iam
COPY --from=build /out/iam-server /out/iam-sync /out/iam-seed /usr/local/bin/
USER iam
EXPOSE 8080
ENTRYPOINT ["iam-server"]
