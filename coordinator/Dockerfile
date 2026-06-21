FROM golang:1.24-alpine AS builder
WORKDIR /build
COPY go.mod .
COPY coordinator/ ./coordinator/
RUN go build -o /out/coordinator ./coordinator/

FROM alpine:latest
COPY --from=builder /out/coordinator /coordinator
CMD ["/coordinator"]
