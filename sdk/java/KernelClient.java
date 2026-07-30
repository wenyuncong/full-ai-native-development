package dev.aidevelopmentkernel.sdk;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;

/**
 * Minimal dependency-free HTTP client. Callers own JSON serialization so this
 * SDK never imposes a framework or domain model on an adopter.
 */
public final class KernelClient {
  private final URI baseUri;
  private final HttpClient client;
  private final String bearerToken;

  public KernelClient(String baseUrl) {
    this(baseUrl, "");
  }

  public KernelClient(String baseUrl, String bearerToken) {
    this.baseUri = URI.create(baseUrl.endsWith("/") ? baseUrl : baseUrl + "/");
    if (!"http".equals(baseUri.getScheme()) && !"https".equals(baseUri.getScheme())) {
      throw new IllegalArgumentException("Kernel base URL must use HTTP or HTTPS");
    }
    this.client = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(10)).build();
    this.bearerToken = bearerToken == null ? "" : bearerToken.trim();
  }

  public String health() throws IOException, InterruptedException {
    return get("healthz");
  }

  public String hosts() throws IOException, InterruptedException {
    return get("v1/hosts");
  }

  public String auditChain() throws IOException, InterruptedException {
    return get("v1/audit/chain");
  }

  public String assetSources() throws IOException, InterruptedException {
    return get("v1/assets/sources");
  }

  public String taskContext(String json) throws IOException, InterruptedException {
    return post("v1/tasks/context", json);
  }

  public String executeCommand(String json) throws IOException, InterruptedException {
    return post("v1/commands/execute", json);
  }

  public String executeWorkflow(String json) throws IOException, InterruptedException {
    return post("v1/workflows/execute", json);
  }

  private String get(String path) throws IOException, InterruptedException {
    return send(request(path).GET().build());
  }

  private String post(String path, String json) throws IOException, InterruptedException {
    return send(request(path)
      .header("Content-Type", "application/json")
      .POST(HttpRequest.BodyPublishers.ofString(json))
      .build());
  }

  private String send(HttpRequest request) throws IOException, InterruptedException {
    HttpResponse<String> response = client.send(request, HttpResponse.BodyHandlers.ofString());
    if (response.statusCode() < 200 || response.statusCode() >= 300) {
      throw new KernelException(response.statusCode(), response.body());
    }
    return response.body();
  }

  private HttpRequest.Builder request(String path) {
    HttpRequest.Builder builder = HttpRequest.newBuilder(baseUri.resolve(path));
    if (!bearerToken.isEmpty()) builder.header("Authorization", "Bearer " + bearerToken);
    return builder;
  }

  public static final class KernelException extends IOException {
    public KernelException(int statusCode, String body) {
      super("Kernel API HTTP " + statusCode + ": " + body);
    }
  }
}
