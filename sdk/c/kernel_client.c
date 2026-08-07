#include "kernel_client.h"

#include <stdio.h>
#include <string.h>

static int post_path(
    const kernel_client *client,
    const char *path,
    const char *body,
    char *response,
    unsigned long response_capacity
) {
    char url[1024];
    const char *token = "";
    size_t base_length;

    if (client == 0 || client->base_url == 0 || client->post == 0 ||
        body == 0 || response == 0 || response_capacity == 0) {
        return -1;
    }
    base_length = strlen(client->base_url);
    if (base_length == 0 || base_length + strlen(path) + 2 >= sizeof(url)) {
        return -2;
    }
    snprintf(url, sizeof(url), "%s%s%s", client->base_url,
        client->base_url[base_length - 1] == '/' ? "" : "/", path);
    if (client->bearer_token != 0 && client->bearer_token[0] != '\0') {
        token = client->bearer_token;
    }
    return client->post(client->context, url, token, body, response, response_capacity);
}

int kernel_execute_command(
    const kernel_client *client,
    const char *command_envelope_json,
    char *response,
    unsigned long response_capacity
) {
    return post_path(client, "v1/commands/execute", command_envelope_json, response, response_capacity);
}

int kernel_task_context(
    const kernel_client *client,
    const char *task_context_request_json,
    char *response,
    unsigned long response_capacity
) {
    return post_path(client, "v1/tasks/context", task_context_request_json, response, response_capacity);
}
