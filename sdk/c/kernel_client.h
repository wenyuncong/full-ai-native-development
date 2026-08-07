#ifndef AI_DEVELOPMENT_KERNEL_CLIENT_H
#define AI_DEVELOPMENT_KERNEL_CLIENT_H

#ifdef __cplusplus
extern "C" {
#endif

typedef int (*kernel_http_post_fn)(
    void *context,
    const char *url,
    const char *authorization,
    const char *body,
    char *response,
    unsigned long response_capacity
);

typedef struct kernel_client {
    const char *base_url;
    const char *bearer_token;
    kernel_http_post_fn post;
    void *context;
} kernel_client;

int kernel_execute_command(
    const kernel_client *client,
    const char *command_envelope_json,
    char *response,
    unsigned long response_capacity
);

int kernel_task_context(
    const kernel_client *client,
    const char *task_context_request_json,
    char *response,
    unsigned long response_capacity
);

#ifdef __cplusplus
}
#endif

#endif
