#include "loader.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "bridge.gen.h"

static void* find_nothing(void* library, const char* name) {
  (void)library;
  (void)name;
  return NULL;
}

void go_forget_library(void) { go_load_core(find_nothing, NULL); }

#ifdef _WIN32

#include <windows.h>

void* go_open_library(const char* path, char** message) {
  wchar_t wide[32768];
  if (MultiByteToWideChar(CP_UTF8, 0, path, -1, wide, 32768)) {
    /* Beside the program and in the system's folders: not the working
       directory, nor PATH. A full path's own folder is searched for what
       it needs. */
    DWORD flags = LOAD_LIBRARY_SEARCH_DEFAULT_DIRS;
    if (strchr(path, '\\') || strchr(path, '/')) flags |= LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR;
    HMODULE library = LoadLibraryExW(wide, NULL, flags);
    if (library) return (void*)library;
  }
  size_t size = strlen(path) + 64;
  *message = malloc(size);
  if (*message) snprintf(*message, size, "%s: Windows error %lu", path, (unsigned long)GetLastError());
  return NULL;
}

static void* find(void* library, const char* name) {
  return (void*)GetProcAddress((HMODULE)library, name);
}

#else

#include <dlfcn.h>

void* go_open_library(const char* path, char** message) {
  void* library = dlopen(path, RTLD_NOW | RTLD_LOCAL);
  if (library) return library;
  const char* error = dlerror();
  *message = strdup(error ? error : "dlopen failed");
  return NULL;
}

static void* find(void* library, const char* name) { return dlsym(library, name); }

#endif

void go_load_library(void* library) { go_load_core(find, library); }
