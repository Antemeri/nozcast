package io.github.antemeri.nozcast

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory

class StringsParityTest {
    @Test
    fun everyLanguageHasTheKeysOfEnglish() {
        val resDir = File("src/main/res")
        val english = keysIn(File(resDir, "values"))
        // Les dossiers de langue sont ceux qui ont des textes : values-v31 n'en a pas.
        val languages = resDir.listFiles { f -> f.name.startsWith("values-") && File(f, "strings.xml").exists() }.orEmpty()
        assertTrue("values-fr is missing", languages.any { it.name == "values-fr" })
        for (dir in languages) {
            val keys = keysIn(dir)
            assertEquals("Missing keys in ${dir.name}", emptyList<String>(), (english - keys).sorted())
            assertEquals("Extra keys in ${dir.name}", emptyList<String>(), (keys - english).sorted())
        }
    }

    private fun keysIn(dir: File): Set<String> {
        val out = mutableSetOf<String>()
        val factory = DocumentBuilderFactory.newInstance()
        dir.listFiles { f -> f.name.startsWith("strings") && f.name.endsWith(".xml") }
            .orEmpty()
            .forEach { file ->
                val doc = factory.newDocumentBuilder().parse(file)
                for (tag in listOf("string", "plurals")) {
                    val nodes = doc.getElementsByTagName(tag)
                    for (i in 0 until nodes.length) {
                        val node = nodes.item(i)
                        val attrs = node.attributes
                        val translatable = attrs.getNamedItem("translatable")?.nodeValue
                        if (translatable == "false") continue
                        val name = attrs.getNamedItem("name")?.nodeValue ?: continue
                        out += "$tag:$name"
                    }
                }
            }
        return out
    }
}
