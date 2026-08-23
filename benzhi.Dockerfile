FROM docker.m.daocloud.io/library/golang:1.26.3-bookworm

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build ./... && go build -o /app/task168-icechron ./cmd/task168-icechron

CMD ["bash"]
