<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue";
import DOMPurify from "dompurify";
import { marked } from "marked";

type User = {
  id: number;
  name: string;
  email: string;
  created_at: string;
};

type ChatMessage = {
  role: "system" | "user" | "assistant";
  content: string;
};

//const backendUrl = import.meta.env.VITE_BACKEND_URL ?? "http://127.0.0.1:8787";
const backendUrl = import.meta.env.VITE_BACKEND_URL ?? "http://localhost:8787";

const users = ref<User[]>([]);
const form = ref<{ id?: number; name: string; email: string }>({ name: "", email: "" });

const chatMessages = ref<ChatMessage[]>([
  { role: "assistant", content: "Hi, ready to help with MCP and data." },
]);
const chatInput = ref("");
const chatViewport = ref<HTMLDivElement | null>(null);
const chatInputRef = ref<HTMLInputElement | null>(null);
const autoScroll = ref(true);
const isStreaming = ref(false);
let scrollScheduled = false;
let streamController: AbortController | null = null;
const canSend = computed(() => chatInput.value.length > 0);

function isNearBottom(el: HTMLElement) {
  const threshold = 48;
  return el.scrollHeight - el.scrollTop - el.clientHeight < threshold;
}

function onChatScroll() {
  const el = chatViewport.value;
  if (!el) return;
  autoScroll.value = isNearBottom(el);
}

function scheduleScroll(force = false) {
  if (scrollScheduled) return;
  scrollScheduled = true;
  requestAnimationFrame(() => {
    scrollScheduled = false;
    const el = chatViewport.value;
    if (!el) return;
    if (force || autoScroll.value) {
      el.scrollTop = el.scrollHeight;
    }
  });
}

const renderer = new marked.Renderer();
marked.setOptions({
  gfm: true,
  breaks: true,
  renderer,
});

function renderMarkdown(source: string) {
  const raw = marked.parse(source ?? "");
  return DOMPurify.sanitize(raw);
}

async function loadUsers() {
  const res = await fetch(`${backendUrl}/api/users`);
  users.value = await res.json();
}

function resetForm() {
  form.value = { name: "", email: "" };
}

function editUser(user: User) {
  form.value = { id: user.id, name: user.name, email: user.email };
}


async function saveUser() {
  if (form.value.id) {
    await fetch(`${backendUrl}/api/users/${form.value.id}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name: form.value.name, email: form.value.email }),
    });
  } else {
    await fetch(`${backendUrl}/api/users`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name: form.value.name, email: form.value.email }),
    });
  }
  resetForm();
  await loadUsers();
}

async function removeUser(id: number) {
  await fetch(`${backendUrl}/api/users/${id}`, { method: "DELETE" });
  await loadUsers();
}

async function sendMessage() {
  const message = chatInput.value.trim();
  if (!message) return;
  if (isStreaming.value) return;

  chatMessages.value.push({ role: "user", content: message });
  chatInput.value = "";
  const payloadMessages = [...chatMessages.value];
  const assistantIndex = chatMessages.value.push({ role: "assistant", content: "" }) - 1;
  autoScroll.value = true;
  scheduleScroll(true);
  chatInputRef.value?.focus();

  isStreaming.value = true;
  streamController = new AbortController();

  try {
    const res = await fetch(`${backendUrl}/api/chat/stream`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        messages: payloadMessages,
      }),
      signal: streamController.signal,
    });

    if (!res.ok || !res.body) {
      const errorText = await res.text();
      chatMessages.value[assistantIndex].content = errorText || "Unable to connect to backend.";
      return;
    }

    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";

    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });
      let idx = buffer.indexOf("\n");
      while (idx !== -1) {
        const line = buffer.slice(0, idx).trim();
        buffer = buffer.slice(idx + 1);
        if (line) {
          handleStreamEvent(line, assistantIndex);
        }
        idx = buffer.indexOf("\n");
      }
    }
  } catch (error) {
    if (!(error instanceof DOMException && error.name === "AbortError")) {
      chatMessages.value[assistantIndex].content += "\n[ERROR] " + String(error);
    }
  } finally {
    isStreaming.value = false;
    streamController = null;
  }
}

function stopStream() {
  streamController?.abort();
  isStreaming.value = false;
}

function handlePrimaryAction() {
  if (isStreaming.value) {
    stopStream();
    return;
  }
  void sendMessage();
}

function handleStreamEvent(line: string, assistantIndex: number) {
  let event: { type: string; data?: any };
  try {
    event = JSON.parse(line);
  } catch {
    return;
  }
  switch (event.type) {
    case "token":
      if (typeof event.data === "string") {
        chatMessages.value[assistantIndex].content += event.data;
        scheduleScroll();
      }
      break;
    case "db_changed":
      if (
        event.data?.reason === "create" ||
        event.data?.reason === "update" ||
        event.data?.reason === "delete"
      ) {
        loadUsers();
      }
      break;
    case "error":
      chatMessages.value[assistantIndex].content += `\n[ERROR] ${event.data ?? ""}`;
      break;
    default:
      break;
  }
}

onMounted(() => {
  loadUsers();
  nextTick(() => scheduleScroll(true));
  chatInputRef.value?.focus();
});

watch(
  () => chatMessages.value.length,
  () => {
    scheduleScroll();
  }
);
</script>
<template>
  <div
    class="flex h-screen flex-col overflow-hidden bg-[radial-gradient(circle_at_top,_#f5eee5,_#f8f4ee_60%,_#efe4d6)] text-zinc-900"
  >
    <header class="mx-auto flex w-full max-w-6xl shrink-0 items-center justify-between px-6 py-8">
      <div>
        <p class="text-xs uppercase tracking-[0.3em] text-zinc-500">CRUD AI MVP</p>
        <h1 class="text-3xl font-semibold">Users + Chat + MCP</h1>
      </div>
      <div class="text-xs text-zinc-500">Tauri v2 · Vue · Bun</div>
    </header>

    <main
      class="mx-auto grid w-full max-w-6xl flex-1 gap-6 overflow-hidden px-6 pb-6 lg:grid-cols-[1.1fr_0.9fr]"
    >
      <section class="rounded-3xl border border-zinc-200 bg-white/80 p-6 shadow-sm">
        <div class="flex items-center justify-between">
          <h2 class="text-lg font-semibold">Users</h2>
          <button
            class="rounded-full border border-zinc-200 px-4 py-2 text-xs uppercase tracking-widest text-zinc-500"
            @click="loadUsers"
          >
            Refresh
          </button>
        </div>

        <form class="mt-6 grid gap-4 md:grid-cols-2" @submit.prevent="saveUser">
          <div class="flex flex-col gap-2">
            <label class="text-xs uppercase tracking-widest text-zinc-500">Name</label>
            <input
              v-model="form.name"
              class="rounded-xl border border-zinc-200 px-4 py-3 text-sm"
              placeholder="Name"
              required
            />
          </div>
          <div class="flex flex-col gap-2">
            <label class="text-xs uppercase tracking-widest text-zinc-500">Email</label>
            <input
              v-model="form.email"
              class="rounded-xl border border-zinc-200 px-4 py-3 text-sm"
              placeholder="email@example.com"
              required
              type="email"
            />
          </div>
          <div class="md:col-span-2 flex gap-3">
            <button class="rounded-xl bg-zinc-900 px-5 py-3 text-sm font-semibold text-white" type="submit">
              {{ form.id ? "Update" : "Create" }}
            </button>
            <button
              v-if="form.id"
              type="button"
              class="rounded-xl border border-zinc-300 px-5 py-3 text-sm"
              @click="resetForm"
            >
              Cancel
            </button>
          </div>
        </form>

        <div class="mt-6 grid gap-3">
          <div
            v-for="user in users"
            :key="user.id"
            class="flex items-center justify-between rounded-2xl border border-zinc-200 bg-white px-4 py-3"
          >
            <div>
              <p class="font-medium">{{ user.name }}</p>
              <p class="text-xs text-zinc-500">{{ user.email }}</p>
            </div>
            <div class="flex gap-2">
              <button
                class="rounded-full border border-zinc-200 px-3 py-1 text-xs uppercase tracking-widest"
                @click="editUser(user)"
              >
                Edit
              </button>
              <button
                class="rounded-full border border-red-200 px-3 py-1 text-xs uppercase tracking-widest text-red-500"
                @click="removeUser(user.id)"
              >
                Delete
              </button>
            </div>
          </div>
          <p v-if="!users?.length" class="text-sm text-zinc-500">No users yet.</p>
        </div>
      </section>

      <section class="flex h-full min-h-0 flex-col rounded-3xl border border-zinc-200 bg-white/90 p-6 shadow-sm">
        <div class="flex items-center justify-between">
          <h2 class="text-lg font-semibold">Chat</h2>
          <span class="text-xs uppercase tracking-widest text-zinc-500">MCP ready</span>
        </div>

        <div
          ref="chatViewport"
          class="mt-4 flex-1 min-h-0 space-y-3 overflow-y-auto rounded-2xl border border-zinc-200 bg-zinc-50 p-4"
          @scroll="onChatScroll"
        >
          <div
            v-for="(message, index) in chatMessages"
            :key="index"
            class="rounded-2xl px-4 py-3"
            :class="message.role === 'user' ? 'bg-white shadow-sm' : 'bg-zinc-900 text-white'"
          >
            <p class="text-xs uppercase tracking-widest opacity-70">{{ message.role }}</p>
            <div
              class="markdown-content mt-2 text-sm leading-relaxed"
              v-html="renderMarkdown(message.content)"
            ></div>
          </div>
        </div>

        <form class="mt-4 flex gap-3" @submit.prevent="handlePrimaryAction">
          <input
            ref="chatInputRef"
            v-model="chatInput"
            class="flex-1 rounded-xl border border-zinc-200 px-4 py-3 text-sm"
            placeholder="Ask something..."
            required
          />
          <button
            class="rounded-xl px-5 py-3 text-sm font-semibold"
            :class="
              isStreaming
                ? 'border border-zinc-300'
                : 'bg-zinc-900 text-white disabled:bg-zinc-300 disabled:text-white/80'
            "
            :disabled="!isStreaming && !canSend"
            type="submit"
          >
            {{ isStreaming ? "Stop" : "Send" }}
          </button>
        </form>
      </section>
    </main>
  </div>
</template>
