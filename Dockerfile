FROM golang:1.27.3-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/document-worker ./cmd/document-worker

FROM debian:bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates libreoffice-writer libreoffice-impress libreoffice-calc \
      qpdf poppler-utils fonts-dejavu-core fonts-liberation \
 && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/document-worker /usr/local/bin/document-worker
USER nobody
ENTRYPOINT ["/usr/local/bin/document-worker"]
