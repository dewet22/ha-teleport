FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod *.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /launcher .

FROM public.ecr.aws/gravitational/teleport-distroless:19.1.0@sha256:c2261ff31850b41b68be19b1396ab3df7df330fec7a562e7a38b70bcc2ec05a5
COPY --from=build /launcher /launcher
COPY licenses/Teleport-Community.txt /usr/share/doc/teleport/LICENSE
USER 0
ENTRYPOINT ["/launcher"]
STOPSIGNAL SIGTERM
