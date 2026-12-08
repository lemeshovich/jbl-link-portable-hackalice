package main

import (
    "context"
    "fmt"
    "net"
    "net/http"
    "os/exec"
    "regexp"
    "strings"
    "time"
)

var pingAddress = regexp.MustCompile(
    `\(([0-9.]+)\)`,
)

func init() {
    transport := http.DefaultTransport.(*http.Transport)

    dialer := &net.Dialer{
        Timeout: 10 * time.Second,
        KeepAlive: 30 * time.Second,
    }

    transport.DialContext = func(
        ctx context.Context,
        network, address string,
    ) (net.Conn, error) {
        host, port, err := net.SplitHostPort(address)
        if err != nil {
            return nil, err
        }

        if net.ParseIP(host) != nil ||
            strings.EqualFold(host, "localhost") {
            return dialer.DialContext(ctx, network, address)
        }

        lookupCtx, cancel := context.WithTimeout(
            ctx, 4*time.Second,
        )
        defer cancel()

        output, _ := exec.CommandContext(
            lookupCtx,
            "/system/bin/ping",
            "-c", "1", host,
        ).CombinedOutput()

        match := pingAddress.FindStringSubmatch(string(output))
        if len(match) < 2 || net.ParseIP(match[1]) == nil {
            return nil, fmt.Errorf(
                "Android DNS lookup failed: %s", host,
            )
        }

        return dialer.DialContext(
            ctx, network,
            net.JoinHostPort(match[1], port),
        )
    }
}
