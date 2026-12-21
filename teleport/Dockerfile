FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod *.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /launcher .

FROM public.ecr.aws/gravitational/teleport-distroless:19.0.3@sha256:2c3bc37066667772c73f65062d938ecb20fcaf765b69c1e0817b0d89ed2277e7
COPY --from=build /launcher /launcher
USER 0
ENTRYPOINT ["/launcher"]
STOPSIGNAL SIGTERM
