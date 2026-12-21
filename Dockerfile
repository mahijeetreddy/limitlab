FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/limitlab ./cmd/limitlab

FROM alpine:3.22
RUN addgroup -S app && adduser -S -G app app
COPY --from=build /out/limitlab /usr/local/bin/limitlab
USER app
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/limitlab"]
