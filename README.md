Go port of [west2-online/login-verify](https://github.com/west2-online/login-verify)

Endpoints:
```log
- POST /api/v1/jwch/user/validateCode  form field: image
  response: { "code": "200", "message": "success", "data": "<int as string>" }

- POST /api/login/validateCode  form field: validateCode
  response: { "message": "<int as string>" }
```

Build:
```sh
go build -o login-verify
```

Docker:
```sh
docker build -t login-verify-go .
docker run -p 8081:8081 login-verify-go
```

docker compose:
```sh
# First remove the # symbols from the file to proceed with the build.
docker compose up -d
```