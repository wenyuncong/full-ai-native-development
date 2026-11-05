using System.Net.Http;
using System.Text;
using System.Text.Json;

namespace AiDevelopmentKernel.Sdk;

public sealed class KernelClient
{
    private readonly HttpClient _client;

    public KernelClient(string baseUrl, HttpClient? client = null, string? bearerToken = null)
    {
        if (!Uri.TryCreate(baseUrl, UriKind.Absolute, out var uri) ||
            (uri.Scheme != Uri.UriSchemeHttp && uri.Scheme != Uri.UriSchemeHttps))
        {
            throw new ArgumentException("Kernel base URL must use HTTP or HTTPS.", nameof(baseUrl));
        }
        _client = client ?? new HttpClient { BaseAddress = uri };
        if (_client.BaseAddress is null) _client.BaseAddress = uri;
        if (!string.IsNullOrWhiteSpace(bearerToken))
        {
            _client.DefaultRequestHeaders.Authorization =
                new System.Net.Http.Headers.AuthenticationHeaderValue("Bearer", bearerToken.Trim());
        }
    }

    public Task<JsonDocument> HealthAsync(CancellationToken cancellationToken = default) =>
        GetAsync("healthz", cancellationToken);
    public Task<JsonDocument> HostsAsync(CancellationToken cancellationToken = default) =>
        GetAsync("v1/hosts", cancellationToken);
    public Task<JsonDocument> AuditChainAsync(CancellationToken cancellationToken = default) =>
        GetAsync("v1/audit/chain", cancellationToken);
    public Task<JsonDocument> AssetSourcesAsync(CancellationToken cancellationToken = default) =>
        GetAsync("v1/assets/sources", cancellationToken);
    public Task<JsonDocument> TaskContextAsync<T>(T request, CancellationToken cancellationToken = default) =>
        PostAsync("v1/tasks/context", request, cancellationToken);
    public Task<JsonDocument> ExecuteCommandAsync<T>(T request, CancellationToken cancellationToken = default) =>
        PostAsync("v1/commands/execute", request, cancellationToken);
    public Task<JsonDocument> ExecuteWorkflowAsync<T>(T request, CancellationToken cancellationToken = default) =>
        PostAsync("v1/workflows/execute", request, cancellationToken);

    private async Task<JsonDocument> GetAsync(string path, CancellationToken cancellationToken)
    {
        using var response = await _client.GetAsync(path, cancellationToken);
        return await ReadAsync(response, cancellationToken);
    }

    private async Task<JsonDocument> PostAsync<T>(string path, T request, CancellationToken cancellationToken)
    {
        var content = new StringContent(JsonSerializer.Serialize(request), Encoding.UTF8, "application/json");
        using var response = await _client.PostAsync(path, content, cancellationToken);
        return await ReadAsync(response, cancellationToken);
    }

    private static async Task<JsonDocument> ReadAsync(HttpResponseMessage response, CancellationToken cancellationToken)
    {
        var body = await response.Content.ReadAsStringAsync(cancellationToken);
        if (!response.IsSuccessStatusCode) throw new KernelApiException((int)response.StatusCode, body);
        return JsonDocument.Parse(body);
    }
}

public sealed class KernelApiException(int statusCode, string body)
    : HttpRequestException($"Kernel API HTTP {statusCode}: {body}")
{
    public new int StatusCode { get; } = statusCode;
}
