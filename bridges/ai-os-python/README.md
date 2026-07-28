# AI-OS Python Bridge

This bridge invokes AI-OS runtime actions through its existing Python-owned APIs.

The bridge should return the AI-OS operation identifier, model trace, and durable evidence references. It must not reimplement agent routing, cognition, model selection, training, distillation, or self-learning behavior in the Kernel.

Recommended first capability:

```text
aios.agent.run.safe
```

The action should be scoped by life or tenant identity, use the runtime's own authorization model, and return a stable execution reference that the Kernel can include in its evidence package.
