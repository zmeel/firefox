# syntax=docker/dockerfile:1

# ---------------------------------------------------------------------------
# Stap 1: Selkies ophalen en controleren.
# Selkies toont het Firefox-venster in je eigen browser.
# ---------------------------------------------------------------------------
FROM debian:trixie-slim AS selkies

ARG SELKIES_VERSION=2.3.1
ARG SELKIES_SHA256=2b8d365558fbbe7fcabc5b40dc5b1be4a2a633c2111ae1e5e354d6daa7bc8cda

RUN apt-get update \
 && apt-get install --yes --no-install-recommends ca-certificates curl

RUN bundle="selkies-${SELKIES_VERSION}-x86_64-linux-gnu" \
 && curl --fail --silent --show-error --location --output /tmp/selkies.tar.gz \
      "https://github.com/selkies-project/selkies/releases/download/${SELKIES_VERSION}/${bundle}.tar.gz" \
 && echo "${SELKIES_SHA256}  /tmp/selkies.tar.gz" | sha256sum --check \
 && tar --extract --gzip --no-same-owner --file /tmp/selkies.tar.gz --directory /opt \
 && mv "/opt/${bundle}" /opt/selkies

# De sleutel waarmee Mozilla zijn pakketten ondertekent.
ADD --checksum=sha256:3ecc63922b7795eb23fdc449ff9396f9114cb3cf186d6f5b53ad4cc3ebfbb11f \
    https://packages.mozilla.org/apt/repo-signing-key.gpg /opt/mozilla.asc

# ---------------------------------------------------------------------------
# Stap 2: de uiteindelijke image, met alleen Firefox en Selkies.
# ---------------------------------------------------------------------------
FROM debian:trixie-slim

# Leeg = nieuwste versie. Vastzetten kan met bijvoorbeeld "162.0.2~build1".
ARG FIREFOX_VERSION=""

COPY --from=selkies --chmod=644 /opt/mozilla.asc /etc/apt/keyrings/mozilla.asc
COPY mozilla.sources mozilla.pref /tmp/apt/

# De inhoudsopgave van Mozilla. Docker kijkt bij elke build of die is veranderd.
# Zo ja, dan wordt Firefox hieronder opnieuw geïnstalleerd en niet uit de cache gehaald.
ADD https://packages.mozilla.org/apt/dists/mozilla/InRelease /tmp/apt/

RUN apt-get update \
 && apt-get install --yes --no-install-recommends ca-certificates \
 && mv /tmp/apt/mozilla.sources /etc/apt/sources.list.d/ \
 && mv /tmp/apt/mozilla.pref /etc/apt/preferences.d/mozilla \
 && apt-get update \
 && apt-get install --yes --no-install-recommends \
      "firefox${FIREFOX_VERSION:+=${FIREFOX_VERSION}}" \
      fonts-liberation fonts-noto-core fonts-noto-color-emoji \
      libavcodec61 libpulse0 procps \
 && rm -rf /var/lib/apt/lists/* /tmp/apt

COPY --from=selkies /opt/selkies /opt/selkies
COPY policies.json /etc/firefox/policies/policies.json
COPY --chmod=755 scripts/ /usr/local/bin/

# Firefox en Selkies draaien als gewone gebruiker, nooit als root.
RUN useradd --uid 1000 --user-group --home-dir /data --shell /usr/sbin/nologin firefox \
 && install --directory --owner=firefox --group=firefox --mode=0700 /data /shared

# Beeld: normale resolutie in plaats van Retina. Dit scheelt de meeste rekenkracht.
ENV SELKIES_USE_CSS_SCALING="true|locked" \
    SELKIES_FRAMERATE="8-60" \
    SELKIES_RATE_CONTROL_MODE="crf,cbr" \
    SELKIES_ENCODER="h264enc" \
    SELKIES_VIDEO_STREAMING_MODE="false" \
    SELKIES_UI_TITLE="Firefox"

# Het vensterbeheer houdt Firefox gemaximaliseerd. Zonder dit wordt Firefox
# schermvullend en verdwijnt de adresbalk.
ENV SELKIES_WM="true" \
    SELKIES_WM_MAXIMIZE="true|locked"

# Alles uit wat voor een browser niet nodig is.
ENV SELKIES_COMMAND_ENABLED="false|locked" \
    SELKIES_ENABLE_SHARING="false|locked" \
    SELKIES_GAMEPAD_ENABLED="false|locked" \
    SELKIES_MICROPHONE_ENABLED="false|locked" \
    SELKIES_PRINTING_ENABLED="false|locked" \
    SELKIES_SECOND_SCREEN="false|locked" \
    SELKIES_WEBCAM_ENABLED="false|locked" \
    SELKIES_SESSION_SWITCH="false" \
    SELKIES_UI_SIDEBAR_SHOW_APPS="false" \
    SELKIES_APP_LOGS="false" \
    SELKIES_WM_BUTTONS="none" \
    SELKIES_WM_KEYBINDS="false" \
    SELKIES_WM_MENUS="false"

ENV HOME=/data
USER firefox
WORKDIR /data
VOLUME /data

# Alleen bereikbaar voor het inlogpoortje, niet vanaf je netwerk.
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=60s CMD ["check-health"]
ENTRYPOINT ["start-container"]
