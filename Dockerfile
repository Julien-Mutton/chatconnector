FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go pages.html ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /whatsmcp . && mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /whatsmcp /whatsmcp
COPY --from=build --chown=nonroot:nonroot /data /data
ENV DATA_DIR=/data LISTEN=:8080
ENTRYPOINT ["/whatsmcp"]
