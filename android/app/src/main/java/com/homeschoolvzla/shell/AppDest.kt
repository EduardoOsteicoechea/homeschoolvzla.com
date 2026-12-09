package com.homeschoolvzla.shell

enum class AppDest(val label: String, val roles: Set<String>) {
    Clases("Clases", emptySet()),
    Salidas("Salidas", emptySet()),
    Proyectos("Proyectos", emptySet()),
    Portafolios("Portafolios", emptySet()),
    Progresos("Progresos", emptySet()),
    Programa("Programa", emptySet()),
    Perfil("Perfil", setOf("tutor", "coordinator")),
    Estudiantes("Estudiantes", setOf("tutor", "coordinator")),
    Tutores("Tutores", setOf("coordinator")),
    Usuarios("Usuarios", setOf("admin")),
    Claves("Claves de API", setOf("admin")),
    Agentes("Agentes de IA", setOf("admin")),
    ;

    fun allowed(role: String): Boolean = roles.isEmpty() || role in roles
}

data class ClassTarget(val student: String, val day: String, val section: String, val sheet: Int)

fun sectionLabel(id: String): String = when (id) {
    "len" -> "Prácticas del Lenguaje"
    "mat" -> "Matemáticas"
    "cie" -> "Ciencias Naturales"
    "ide" -> "Identidad"
    "bib" -> "Biblia"
    "eng" -> "Inglés"
    "ia" -> "Inteligencia artificial"
    else -> id
}
