# own-redis

## how to build
```bash
go build -o own-redis ./cmd
```

## how to run
```bash
./own-redis --port 8080
```

## how to test
Type in a new terminal
```bash
nc -u 0.0.0.0 8080
```
to run `udp`.

