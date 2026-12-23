# ----------构建阶段-----------
FROM golang:1.27-alpine AS builder

WORKDIR /src
COPY go.mod ./
COPY *.go ./

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/findings-api .

# ---------运行阶段------------
FROM alpine:3.22

WORKDIR /app
RUN adduser -D -H -u 10001 appuser

COPY --from=builder /out/findings-api /app/findings-api
COPY findings.json /app/findings.json

USER appuser
EXPOSE 8080
ENTRYPOINT ["/app/findings-api"]