//go:build linux && cgo && alpm_lab

#include <alpm.h>
#include <alpm_list.h>
#include <stdlib.h>

extern void darfinosLabQuestion(void *context, alpm_question_t *question);

int darfinos_lab_set_question_callback(alpm_handle_t *handle, void *context) {
    return alpm_option_set_questioncb(handle, darfinosLabQuestion, context);
}

int darfinos_lab_question_type(alpm_question_t *question) {
    return question->type;
}

void darfinos_lab_answer(alpm_question_t *question, int answer) {
    question->any.answer = answer;
}

char *darfinos_lab_dependency(alpm_question_t *question) {
    return alpm_dep_compute_string(question->select_provider.depend);
}

alpm_list_t *darfinos_lab_providers(alpm_question_t *question) {
    return question->select_provider.providers;
}

int darfinos_lab_prepare(alpm_handle_t *handle) {
    alpm_list_t *details = NULL;
    int result = alpm_trans_prepare(handle, &details);
    if (result != 0) {
        switch (alpm_errno(handle)) {
        case ALPM_ERR_PKG_INVALID_ARCH:
            alpm_list_free_inner(details, free);
            break;
        case ALPM_ERR_UNSATISFIED_DEPS:
            for (alpm_list_t *item = details; item; item = item->next) {
                alpm_depmissing_free(item->data);
            }
            break;
        case ALPM_ERR_CONFLICTING_DEPS:
            for (alpm_list_t *item = details; item; item = item->next) {
                alpm_conflict_free(item->data);
            }
            break;
        default:
            break;
        }
    }
    alpm_list_free(details);
    return result;
}
