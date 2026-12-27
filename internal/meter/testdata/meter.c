/* MIMI_XGO_meter's plug-in, for this module's tests: what mimi_xgo_meter.xml says.
   It has no header of its own, as no binding reads one: the types are here. */
#include <mitsuami/mitsuami.h>
#include <stdio.h>
#include <string.h>

#ifdef _WIN32
#define EXPORT __declspec(dllexport)
#else
#define EXPORT __attribute__((visibility("default")))
#endif

#define NUMBER 12001
#define VALUE(offset) (1000000000 + (NUMBER - 1) * 1000 + (offset))
#define LEVEL_ERROR ((MimiResult) - VALUE(1))

typedef struct {
  double min, max;
} Range;
typedef void (*Callback)(MimiNode, Range, MimiExtent2Df, double, void*);
typedef struct {
  MimiStructureType type;
  const void* next;
  MimiNode parent;
  void* userData;
  MimiFlags64 flags;
  const char* label;
  Range range;
  uint32_t unitCount;
  const char* const* units;
} CreateInfo;
typedef struct {
  MimiStructureType type;
  const void* next;
  MimiNode node;
  void* nodeUserData;
  double level;
  const char* text;
} LevelChanged;
typedef struct {
  MimiStructureType type;
  const void* next;
  MimiRequest request;
  void* userData;
  MimiRequestOutcome outcome;
  double level;
} Read;
typedef struct {
  MimiStructureType type;
  const void* next;
  uint32_t count;
} Counted;

typedef struct {
  MimiInstance instance;
  MimiNode node;
  char label[32], unit[8];
  Range range;
  double level;
  Callback callback;
  void* callbackData;
  MimiRequest reading;
  void* readingData;
} Meter;

/* One thread's, and few: a test's. They're all forgotten as an instance ends. */
static Meter meters[64];
static uint32_t count;

static struct {
  PFN_mimiRegisterExtension registerExtension;
  PFN_mimiCreateNode createNode;
  PFN_mimiSetTextProperty setText;
  PFN_mimiEmitEvent emit;
  PFN_mimiCreateRequest createRequest;
  PFN_mimiAnswerRequest answer;
  PFN_mimiPostCallback post;
} api;

static Meter* find(MimiNode node) {
  for (uint32_t i = 0; i < count; i++)
    if (meters[i].node == node) return &meters[i];
  return NULL;
}

static void words(const Meter* m, char out[64]) { snprintf(out, 64, "%s: %g %s", m->label, m->level, m->unit); }

static MimiResult create(MimiInstance instance, const CreateInfo* info, MimiNode* node) {
  if (info->type != (MimiStructureType)VALUE(1) || !info->unitCount || count == 64)
    return MIMI_ERROR_VALIDATION_FAILURE;
  Meter* m = &meters[count];
  memset(m, 0, sizeof *m);
  m->instance = instance;
  snprintf(m->label, sizeof m->label, "%s", info->label ? info->label : "");
  for (uint32_t i = 0; i < info->unitCount && !m->unit[0]; i++)
    if (strlen(info->units[i]) < sizeof m->unit) strcpy(m->unit, info->units[i]);
  m->range = info->range;
  m->level = info->flags & 1 ? info->range.max : info->range.min;
  char text[64];
  words(m, text);
  MimiNodeCreateInfo text_info = {.type = MIMI_TYPE_NODE_CREATE_INFO,
                                  .kind = MIMI_NODE_KIND_TEXT,
                                  .parent = info->parent,
                                  .userData = info->userData,
                                  .text = text};
  MimiResult result = api.createNode(instance, &text_info, &m->node);
  if (result < 0) return result;
  count++;
  *node = m->node;
  return MIMI_SUCCESS;
}

static MimiResult set_level(MimiNode node, double level) {
  Meter* m = find(node);
  if (!m) return MIMI_ERROR_HANDLE_INVALID;
  if (!(level >= m->range.min && level <= m->range.max)) return LEVEL_ERROR;
  m->level = level;
  char text[64];
  words(m, text);
  MimiResult result = api.setText(node, MIMI_TEXT_PROPERTY_TEXT, text);
  if (result < 0) return result;
  MimiExtent2Df size = {3, 4};
  if (m->callback) m->callback(node, m->range, size, level, m->callbackData);
  LevelChanged event = {.type = (MimiStructureType)VALUE(101), .node = node, .level = level, .text = text};
  return api.emit(m->instance, (const MimiEventDataBaseHeader*)&event);
}

static MimiResult set_range(MimiNode node, Range range) {
  Meter* m = find(node);
  if (!m) return MIMI_ERROR_HANDLE_INVALID;
  m->range = range;
  return MIMI_SUCCESS;
}

static MimiResult set_callback(MimiNode node, Callback callback, void* userData) {
  Meter* m = find(node);
  if (!m) return MIMI_ERROR_HANDLE_INVALID;
  m->callback = callback;
  m->callbackData = userData;
  return MIMI_SUCCESS;
}

static MimiResult get_unit(MimiNode node, char unit[8]) {
  Meter* m = find(node);
  if (!m) return MIMI_ERROR_HANDLE_INVALID;
  memcpy(unit, m->unit, 8);
  return MIMI_SUCCESS;
}

static void cancelled(MimiRequest request, void* meter) {
  (void)request;
  ((Meter*)meter)->reading = 0;
}

static void answer_reading(void* meter) {
  Meter* m = meter;
  if (!m->reading) return;
  Read event = {.type = (MimiStructureType)VALUE(200),
                .request = m->reading,
                .userData = m->readingData,
                .outcome = MIMI_REQUEST_OUTCOME_COMPLETED,
                .level = m->level};
  m->reading = 0;
  api.answer(event.request, (const MimiEventDataBaseHeader*)&event);
}

/* A turn more: a request ends with its node once the node's end is told, and one
   answered before that is answered. */
static void read_soon(void* meter) {
  Meter* m = meter;
  if (m->reading) api.post(m->instance, answer_reading, m);
}

static MimiResult read_level(MimiNode node, void* userData, MimiRequest* request) {
  Meter* m = find(node);
  if (!m) return MIMI_ERROR_HANDLE_INVALID;
  if (m->reading) return MIMI_ERROR_CALL_ORDER_INVALID;
  MimiRequestCreateInfo info = {.type = MIMI_TYPE_REQUEST_CREATE_INFO,
                                .node = node,
                                .userData = userData,
                                .answerType = (MimiStructureType)VALUE(200),
                                .answerSize = sizeof(Read),
                                .pfnCancelled = cancelled,
                                .extensionData = m};
  MimiResult result = api.createRequest(m->instance, &info, &m->reading);
  if (result < 0) return result;
  m->readingData = userData;
  if (request) *request = m->reading;
  return api.post(m->instance, read_soon, m);
}

static MimiResult count_meters(MimiInstance instance) {
  Counted event = {.type = (MimiStructureType)VALUE(300), .count = count};
  return api.emit(instance, (const MimiEventDataBaseHeader*)&event);
}

static void ending(MimiInstance instance) {
  (void)instance;
  count = 0;
}

EXPORT MimiResult mimiExtensionMain(const MimiExtensionLoadInfo* info) {
  const struct {
    const char* name;
    PFN_mimiVoidFunction* slot;
  } needs[] = {
      {"mimiRegisterExtension", (PFN_mimiVoidFunction*)&api.registerExtension},
      {"mimiCreateNode", (PFN_mimiVoidFunction*)&api.createNode},
      {"mimiSetTextProperty", (PFN_mimiVoidFunction*)&api.setText},
      {"mimiEmitEvent", (PFN_mimiVoidFunction*)&api.emit},
      {"mimiCreateRequest", (PFN_mimiVoidFunction*)&api.createRequest},
      {"mimiAnswerRequest", (PFN_mimiVoidFunction*)&api.answer},
      {"mimiPostCallback", (PFN_mimiVoidFunction*)&api.post},
  };
  for (size_t i = 0; i < sizeof needs / sizeof *needs; i++) {
    MimiResult result = info->pfnGetProcAddr(MIMI_NULL_HANDLE, needs[i].name, needs[i].slot);
    if (result < 0) return result;
  }
  const MimiExtensionFunction functions[] = {
      {"mimiCreateMeterXGO", (PFN_mimiVoidFunction)create},
      {"mimiSetMeterLevelXGO", (PFN_mimiVoidFunction)set_level},
      {"mimiSetMeterRangeXGO", (PFN_mimiVoidFunction)set_range},
      {"mimiSetMeterCallbackXGO", (PFN_mimiVoidFunction)set_callback},
      {"mimiGetMeterUnitXGO", (PFN_mimiVoidFunction)get_unit},
      {"mimiReadMeterXGO", (PFN_mimiVoidFunction)read_level},
      {"mimiCountMetersXGO", (PFN_mimiVoidFunction)count_meters},
  };
  MimiExtensionRegistrationInfo registration = {.type = MIMI_TYPE_EXTENSION_REGISTRATION_INFO,
                                                .apiVersion = MIMI_CURRENT_API_VERSION,
                                                .extensionName = "MIMI_XGO_meter",
                                                .extensionVersion = 1,
                                                .extensionNumber = NUMBER,
                                                .functionCount = sizeof functions / sizeof *functions,
                                                .functions = functions,
                                                .pfnInstanceEnding = ending};
  return api.registerExtension(&registration);
}
