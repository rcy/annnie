FROM golang:1.26-bookworm AS builder
ARG rev=dev
ARG msg=
WORKDIR /work
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# strip quotes from the commit message so it can't break the -ldflags quoting
RUN msg=$(printf '%s' "$msg" | tr -d "'\"") && \
    go build -ldflags="-X goirc/commit.Rev=$rev -X 'goirc/commit.Msg=$msg'" -o app .

FROM debian:bookworm
RUN apt-get update && apt-get install -y bsdgames ca-certificates curl pup jq ddate ffmpeg sqlite3 wamerican
WORKDIR /work
COPY --from=builder /work/app .
EXPOSE 8080
CMD ["./app"]
