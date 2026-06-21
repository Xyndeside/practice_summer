FROM golang:1.24-alpine AS builder
WORKDIR /build
COPY go.mod .
COPY node/ ./node/
COPY client/ ./client/
RUN go build -o /out/node ./node/

FROM alpine:latest
COPY --from=builder /out/node /node
CMD ["/node"]
