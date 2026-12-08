package io.westlakehive.iam;

import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.util.Map;

/** Keycloak client_credentials token source with in-memory caching. */
public final class ClientCredentials implements TokenSource {
    private final String tokenUrl;
    private final String clientId;
    private final String clientSecret;
    private final HttpClient http;
    private String token;
    private Instant expiresAt = Instant.EPOCH;

    public ClientCredentials(String tokenUrl, String clientId, String clientSecret) {
        this(tokenUrl, clientId, clientSecret, HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(10)).build());
    }

    public ClientCredentials(String tokenUrl, String clientId, String clientSecret, HttpClient http) {
        this.tokenUrl = tokenUrl;
        this.clientId = clientId;
        this.clientSecret = clientSecret;
        this.http = http;
    }

    @Override
    public synchronized String getToken() throws Exception {
        if (token != null && Instant.now().isBefore(expiresAt.minusSeconds(30))) {
            return token;
        }
        String form = "grant_type=client_credentials"
                + "&client_id=" + URLEncoder.encode(clientId, StandardCharsets.UTF_8)
                + "&client_secret=" + URLEncoder.encode(clientSecret, StandardCharsets.UTF_8);
        HttpRequest request = HttpRequest.newBuilder(URI.create(tokenUrl))
                .timeout(Duration.ofSeconds(10))
                .header("Content-Type", "application/x-www-form-urlencoded")
                .POST(HttpRequest.BodyPublishers.ofString(form))
                .build();
        HttpResponse<String> response = http.send(request, HttpResponse.BodyHandlers.ofString());
        if (response.statusCode() < 200 || response.statusCode() >= 300) {
            throw new IllegalStateException("token endpoint returned " + response.statusCode() + ": " + response.body());
        }
        Map<String, Object> body = Json.parseObject(response.body());
        Object accessToken = body.get("access_token");
        if (!(accessToken instanceof String) || ((String) accessToken).isEmpty()) {
            throw new IllegalStateException("token response has no access_token");
        }
        token = (String) accessToken;
        int expiresIn = body.get("expires_in") instanceof Number ? ((Number) body.get("expires_in")).intValue() : 60;
        expiresAt = Instant.now().plusSeconds(Math.max(expiresIn, 1));
        return token;
    }
}
