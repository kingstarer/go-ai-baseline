# 后端镜像：多阶段构建，产出静态二进制（server + migrate），运行镜像为 alpine。
# 迁移 SQL 与物模型 JSON 用 go:embed 编进二进制，镜像自包含。

FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 10001 app
WORKDIR /app
COPY --from=build /out/server /out/migrate ./
USER app
EXPOSE 8080
# 默认起服务；执行迁移用 `docker run --entrypoint /app/migrate <镜像>` 或 compose 的 migrate 服务
CMD ["/app/server"]
