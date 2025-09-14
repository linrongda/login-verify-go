FROM golang:1.21 AS builder
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/login-verify ./main.go

FROM scratch
COPY --from=builder /bin/login-verify /bin/login-verify
COPY LoginVerifycode /LoginVerifycode
EXPOSE 8081
ENTRYPOINT ["/bin/login-verify"]
