# Medi Queue Backend

Backend API สำหรับโปรเจกต์ Medi Queue พัฒนาด้วย Go และ Gin ปัจจุบันมี health-check endpoint สำหรับตรวจสอบว่าเซิร์ฟเวอร์ทำงานอยู่

## ความต้องการของระบบ

- Go 1.26.5 หรือใหม่กว่า

## เริ่มต้นใช้งาน

โคลนโปรเจกต์และเข้าไปยังโฟลเดอร์:

```bash
git clone <repository-url>
cd medi-queue-backend
```

### เชื่อมต่อ PostgreSQL บน Supabase

1. คัดลอก `.env.local.example` เป็น `.env.local` ที่โฟลเดอร์หลักของโปรเจกต์
2. ใน [Supabase Dashboard](https://supabase.com/dashboard) เปิดโปรเจกต์ เลือก **Connect** แล้วคัดลอก URI ของ **Session pooler** พอร์ต `5432` มาใส่ใน `DATABASE_URL`
3. แทนที่ตัวแปรรหัสผ่านด้วยรหัสผ่านฐานข้อมูลที่ผ่านการเข้ารหัสแบบ URL และใส่ `?sslmode=require` ท้าย URI หากมีพารามิเตอร์อื่นอยู่แล้วให้ใช้ `&sslmode=require`

Git ติดตามไฟล์ `.env` อยู่ ห้ามใส่รหัสผ่านในไฟล์นั้น ใช้ `.env.local` หรือกำหนด `DATABASE_URL` ผ่าน environment ของเซิร์ฟเวอร์โดยตรง

เมื่อกำหนด URL แล้ว API จะตรวจการเชื่อมต่อก่อนเปิดพอร์ต หากสำเร็จจะแสดง `PostgreSQL connected` หากเชื่อมต่อไม่ได้ API จะหยุดทำงาน หากไม่ได้กำหนด URL ยังใช้ API เดิมได้โดยไม่มีฐานข้อมูล

### Database migrations

รันจากโฟลเดอร์หลักโดยใช้ `DATABASE_URL` ของ Supabase Session pooler หรือ Direct connection

```bash
go run ./cmd/migrate up
go run ./cmd/migrate version
```

คำสั่ง `up` ใช้ไฟล์ใน `migrations/` และเก็บเวอร์ชันใน `medi_migrations.schema_migrations` แยกจากการเปิด API

**ระวัง** คำสั่ง `go run ./cmd/migrate down` ย้อนกลับหนึ่งเวอร์ชัน สำรองข้อมูลก่อนย้อนเวอร์ชัน

- ก่อนย้อนจากเวอร์ชัน 4 ตรวจว่า `SELECT count(*) FROM public.tenants WHERE deleted_at IS NOT NULL` ได้ 0 หากยังมีคลินิกที่ลบไว้ migration จะหยุดและอาจทิ้งสถานะ dirty เพื่อป้องกันคลินิกที่ลบไปแล้วกลับมาแสดงในเวอร์ชัน 3
- จากเวอร์ชัน 3 จะลบข้อมูลโปรไฟล์คลินิกที่เพิ่มและเวลาเปิดทำการ จากเวอร์ชัน 2 จะลบทั้ง 9 ตารางที่เพิ่มพร้อมข้อมูล และเปลี่ยน `users.role_id` กลับเป็น UUID จากเวอร์ชัน 1 จะลบตาราง `public.users` ด้วย

ก่อนเปลี่ยนระหว่างเวอร์ชัน 1 และ 2 ทั้งสองทิศทาง ให้ตรวจว่า `SELECT count(*) FROM public.users WHERE role_id IS NOT NULL` ได้ 0 หากมีการกำหนดบทบาทอยู่ ให้เตรียมแผนย้ายสิทธิ์ก่อน เพราะ migration จะหยุดและอาจทิ้งสถานะ dirty เพื่อป้องกันการสูญเสียสิทธิ์เดิม

### ผู้ใช้และบทบาทของแต่ละคลินิก

`users.id` และทุกคอลัมน์ `user_id` ที่อ้างอิงผู้ใช้เป็น UUID ตารางอื่นใช้ integer identity เป็นคีย์หลัก บทบาทเริ่มต้นใน `roles` แบ่งตามขอบเขตดังนี้

| ID | บทบาท | หน้าที่ | คอลัมน์ที่ใช้กำหนดสิทธิ์ |
|---|---|---|---|
| 1 | Super Admin | ดูแลแพลตฟอร์ม SaaS | `users.role_id` |
| 2 | Clinic Admin | เจ้าของหรือผู้ดูแลคลินิก | `users.role_id` สำหรับจัดการคลินิก และ `tenant_members.role_id` สำหรับงานภายในคลินิก |
| 3 | Staff / Receptionist | เจ้าหน้าที่รับนัดหมาย | `tenant_members.role_id` |
| 4 | Doctor / Dentist | แพทย์หรือทันตแพทย์ | `tenant_members.role_id` |
| 5 | Patient | ผู้ป่วย | `tenant_members.role_id` |

- ตั้งแต่ migration 6 เป็นต้นไป `users.role_id` เก็บบทบาทได้หนึ่งรายการจาก `roles.id` หรือเป็น `NULL` เฉพาะค่า 1 ให้สิทธิ์ Super Admin ส่วนสิทธิ์ในคลินิกตรวจจาก `tenant_members` การล็อกอินไม่สร้างสมาชิกคลินิกให้อัตโนมัติ
- ก่อนย้อนกลับไปเวอร์ชัน 5 ให้ตรวจว่า `SELECT count(*) FROM public.users WHERE role_id <> 1` ได้ 0 มิฉะนั้นการย้อนกลับจะล้มเหลวและอาจทำให้ migration อยู่ในสถานะ dirty
- `tenant_members` อนุญาตหนึ่งบทบาทต่อคู่คลินิกและผู้ใช้ ผู้ใช้คนเดียวอยู่ได้หลายคลินิก แต่ `doctors.user_id` ไม่ซ้ำทั้งตาราง จึงสร้างโปรไฟล์แพทย์ได้เพียงคลินิกเดียวต่อบัญชี
- `user_details` เก็บข้อมูลเพิ่มเติมได้หนึ่งรายการต่อผู้ใช้ ชื่อจาก Auth0 ยังอยู่ใน `users` และไม่ได้คัดลอกไป `user_details` อัตโนมัติ
- `patients` ใช้ HN ที่ไม่ซ้ำภายในคลินิก ผู้ป่วยยังไม่มีบัญชีได้ แต่ `appointments.user_id` ต้องอ้างถึงบัญชีผู้ใช้ และแพทย์ต้องอยู่ในคลินิกเดียวกับนัด
- `doctor_schedules` เก็บเวลาทำการแบบ `TIME` ส่วน `doctor_holidays` และ `appointments` ใช้ `TIMESTAMPTZ`
- เปิด RLS และถอนสิทธิ์ของ `anon` กับ `authenticated` ในตารางเหล่านี้ API ที่ใช้บัญชีฐานข้อมูลซึ่งข้าม RLS ได้ ต้องตรวจบทบาทและกรองคลินิกตามผู้ใช้ที่ล็อกอินทุกครั้ง

ทดสอบการย้าย schema ขึ้นและลงใน transaction ที่ rollback อัตโนมัติด้วย PowerShell

```powershell
$env:TEST_POSTGRES = '1'
go test -count=1 ./cmd/migrate
```

### รัน API

```bash
go mod download
go run ./cmd/api
```

เซิร์ฟเวอร์จะทำงานที่ `http://localhost:8080`

### ทดสอบ API ด้วย Swagger UI

1. ตั้งค่า `SWAGGER_ENABLED=true` ใน `.env.local` แล้วเริ่มเซิร์ฟเวอร์ใหม่
2. เปิด [Swagger UI](http://localhost:8080/swagger/) กด **Authorize** วาง access token โดยไม่ต้องใส่คำว่า `Bearer` แล้วกด **Authorize** และ **Close** เมื่อรีเฟรชหน้าต้องใส่ token ใหม่
3. กด **Try it out** และ **Execute** ที่ `GET /api/v1/me` เพื่อซิงก์ผู้ใช้ จากนั้นเรียก `GET /api/v1/tenants` เพื่อดู `id` สำหรับทดสอบคลินิก

Swagger UI และ [OpenAPI JSON](http://localhost:8080/swagger/openapi.json) เปิดให้เข้าถึงได้โดยไม่ต้องล็อกอินเฉพาะเมื่อกำหนด `SWAGGER_ENABLED=true` การเรียก API ยังตรวจสิทธิ์ตามเดิมและเขียนลงฐานข้อมูลที่ตั้งค่าไว้จริง

## API

### ผู้ใช้ที่ล็อกอินผ่าน Auth0

ให้ frontend ขอ access token สำหรับ `AUTH0_AUDIENCE` พร้อม scope `openid profile email` แล้วเรียก `GET /api/v1/me` หลังล็อกอิน โดยส่ง `Authorization: Bearer <access_token>`

ครั้งแรกที่พบ `sub` ใหม่ ระบบอ่าน `/userinfo` จาก Auth0 ตรวจว่า `sub` ตรงกัน แล้วสร้างผู้ใช้จาก `email`, `given_name` และ `family_name` ค่าที่ไม่มีและ `role_id` จะเป็น `null` ครั้งถัดไประบบอ่านข้อมูลจาก PostgreSQL โดยไม่เขียนทับโปรไฟล์เดิม ผลลัพธ์มี `authenticated`, `sub` และ `user`

หากไม่มี token หรือ token ไม่ถูกต้อง ระบบตอบ 401 หาก Auth0 ปฏิเสธการอ่านโปรไฟล์จะตอบ 403 หากตรวจโปรไฟล์ไม่ได้จะตอบ 502 และหากฐานข้อมูลไม่พร้อมจะตอบ 503

ทดสอบด้วย `api-tests.http` โดยตั้ง `AUTH0_ACCESS_TOKEN` ใน environment ของ HTTP client อย่าบันทึก token ลง Git

### สร้างคลินิก

ให้ Next.js ฝั่ง server ใช้ access token ของผู้ใช้เช่นเดียวกับการเรียก `/api/v1/me` แล้วส่ง JSON ตาม [ตัวอย่างข้อมูลคลินิก](cmd/api/testdata/clinic.json) ไปที่ `POST /api/v1/tenants` พร้อม `Content-Type: application/json` และ `Authorization: Bearer <access_token>`

- ต้องมีบัญชีที่ซิงก์จาก Auth0 แล้วและมี `users.role_id` เป็น 1 หรือ 2 ระบบกำหนดผู้สร้างเป็น Clinic Admin ใน `tenant_members` ของคลินิกใหม่โดยคงบทบาทระดับแพลตฟอร์มไว้ ไม่รับ `user_id`, `tenant_id` หรือ `role_id` จากผู้ส่ง
- ต้องระบุ `tenant_name` ที่ไม่ซ้ำ หากส่ง `clinic_code` ต้องไม่ว่างและไม่ซ้ำโดยไม่แยกตัวอักษรพิมพ์ใหญ่และเล็ก ค่าเริ่มต้นของ `timezone` คือ `Asia/Bangkok` และ `is_active` คือ `true`
- รับ `address` เป็น object และเก็บในคอลัมน์ของ `tenants` ให้ส่งเบอร์โทร เลขใบอนุญาต และรหัสไปรษณีย์เป็นข้อความเพื่อรักษาเลขศูนย์นำหน้า
- `opening_hours` เก็บใน `tenant_opening_hours` วันจันทร์คือ 1 ถึงวันอาทิตย์คือ 7 ส่งได้วันละหนึ่งรายการ วันเปิดต้องใช้เวลา `HH:MM` ในเขตเวลาของคลินิกและปิดหลังเวลาเปิดในวันเดียวกัน วันปิดให้ส่ง `is_open: false` และเวลาทั้งสองเป็น `null`
- เมื่อบันทึกครบทั้งสามตาราง API ตอบ `201 Created` พร้อมข้อมูลคลินิกที่ระดับบนสุด รวม `id`, `created_at`, `updated_at`, `role_id` และ `role_name` ใช้ URL ใน header `Location` เพื่อโหลดข้อมูลกลับด้วย `GET /api/v1/tenants/:tenant_id`
- ข้อมูลไม่ถูกต้องตอบ 400 ไม่มี token หรือ token ผิดตอบ 401 สิทธิ์ไม่พอตอบ 403 ชื่อหรือรหัสซ้ำตอบ 409 หากบันทึกไม่สำเร็จจะ rollback และตอบ 503

### คลินิกของผู้ใช้

หลังเรียก `GET /api/v1/me` ให้ส่ง Bearer token เดิมกับทั้งสองเส้นทาง

| เส้นทาง | ผลลัพธ์ |
|---|---|
| `GET /api/v1/tenants` | รายการคลินิกที่จัดการได้ใน `tenants` ใช้ `id` เป็น `tenant_id` มี `created_by` และ `clinic_admins` |
| `GET /api/v1/tenants/:tenant_id/me` | สิทธิ์จัดการของตัวเองในคลินิกที่เลือก ประกอบด้วย `tenant_id`, `tenant_name`, `user_id`, `role_id` และ `role_name` |
| `GET /api/v1/tenants/:tenant_id` | อ่านโปรไฟล์พร้อมที่อยู่และเวลาเปิดทำการ |
| `PATCH /api/v1/tenants/:tenant_id` | แก้ไขบางฟิลด์ สำเร็จได้ 200 และ JSON รูปแบบเดียวกับ GET รายละเอียด |
| `DELETE /api/v1/tenants/:tenant_id` | ลบแบบ soft delete สำเร็จได้ 204 |

Super Admin (`users.role_id = 1`) จัดการได้ทุกคลินิกโดยไม่ต้องเป็นสมาชิก ส่วน Clinic Admin (`users.role_id = 2`) จัดการได้เฉพาะคลินิกที่ `created_by` ตรงกับ `users.id` ของตน คลินิกที่ไม่มีผู้สร้างจึงจัดการได้เฉพาะ Super Admin หากไม่มีสิทธิ์ระบบตอบ 403

### การแก้ไขและลบคลินิก

ให้ frontend ส่งเฉพาะฟิลด์ที่ต้องการแก้ไขด้วย `PATCH` และ `Content-Type: application/json` ตัวอย่างใน [api-tests.http](api-tests.http)

- แก้ไข `tenant_name`, `description`, `phone_number`, `email`, `logo_url`, `note`, `address` และ `opening_hours` ได้ ฟิลด์ที่ไม่ได้ส่งจะคงค่าเดิม ส่ง `null` เพื่อล้างค่าในช่องที่อนุญาต เช่น `email` หรือ `address.latitude`
- ส่งเฉพาะช่องที่เปลี่ยนใน `address` ได้ ส่วน `opening_hours` ส่งเฉพาะวันที่ต้องการแก้ไข โดยระบุข้อมูลให้ครบสำหรับวันนั้น การแก้โปรไฟล์และตารางเวลาทำใน transaction เดียวกัน
- `is_active` แก้ไขได้ตามสิทธิ์จัดการคลินิก เมื่อปิดใช้งานชั่วคราว คลินิกยังอยู่ในรายการและเปิดใหม่ได้ด้วย `{"is_active":true}`
- ห้ามส่ง `clinic_code`, `license_number`, `clinic_type`, `timezone`, ID, บทบาท หรือฟิลด์อื่นนอกเหนือจากที่อนุญาต ระบบตอบ 400 ทั้งคำขอหากมีฟิลด์ต้องห้าม และตอบ 409 หากชื่อซ้ำ
- `DELETE` บันทึก `deleted_at`, `deleted_by` และตั้ง `is_active=false` โดยเก็บข้อมูลสมาชิก ผู้ป่วย และนัดหมายไว้ ไม่ยกเลิกนัดอัตโนมัติ คลินิกจะหายจากรายการและเส้นทางรายคลินิกตอบ 403 ชื่อและรหัสเดิมยังถูกจองไว้ ไม่มีเส้นทางกู้คืนผ่าน API

**สำหรับผู้พัฒนา** ใช้กลุ่ม `manage` สำหรับจัดการคลินิก และกลุ่ม `clinic` สำหรับงานภายในคลินิกที่ตรวจสมาชิกผ่าน `RequireTenant`

อ่านสมาชิกจาก `member, ok := middleware.CurrentMembership(c)` และหยุดทำงานหาก `!ok` การตรวจสมาชิกไม่เพิ่มเงื่อนไขใน SQL ให้อัตโนมัติ

- ตารางที่มี `tenant_id` ใช้ `db.Scopes(member.Scope)` เมื่ออ่าน แก้ไข หรือลบข้อมูล
- ตาราง `doctor_schedules` และ `doctor_holidays` ใช้ `db.Scopes(member.DoctorScope)` เพื่อกรองผ่านแพทย์
- เมื่อสร้างข้อมูล ให้ใช้ `member.TenantID` จากสมาชิกที่ตรวจสอบแล้ว และตรวจว่า ID ที่อ้างอิงอยู่ในคลินิกเดียวกัน

### Doctor Management

ใช้ migration เวอร์ชัน 5 และส่ง Auth0 Bearer token กับทุกคำขอ ตัวอย่างอยู่ใน [api-tests.http](api-tests.http) และ [JSON สำหรับเพิ่มแพทย์](cmd/api/testdata/doctor.json)

เรียก `GET /api/v1/specialties` เพื่อโหลดความเชี่ยวชาญจาก `data` ใช้ ID ที่ได้รับจาก API เมื่อสร้างหรือแก้ไขแพทย์

เส้นทางต่อไปนี้ต่อท้าย `/api/v1/tenants/:tenant_id/doctors`

| วิธี | เส้นทางย่อย | ผลลัพธ์ |
|---|---|---|
| GET | ไม่มี | `data` และ `pagination` รองรับ `page`, `limit` (1–100), `search`, `specialty_id`, `is_active` |
| POST | ไม่มี | 201 พร้อมโปรไฟล์ ความเชี่ยวชาญ และตารางตรวจ |
| GET, PATCH | `/:doctor_id` | 200 พร้อมโปรไฟล์ล่าสุด |
| DELETE | `/:doctor_id` | 204 ซ่อนแพทย์และคงประวัตินัดหมายไว้ |
| GET, PUT | `/:doctor_id/schedules` | 200 พร้อม `schedules` และเวลาพักใน `breaks` |
| GET | `/:doctor_id/holidays` | `holidays` กรองช่วงเวลาทับซ้อนด้วย `from` และ `to` รูปแบบ RFC 3339 |
| POST | `/:doctor_id/holidays` | 201 พร้อมวันหยุดที่สร้าง |
| PATCH, DELETE | `/:doctor_id/holidays/:holiday_id` | 200 พร้อมวันหยุดที่แก้ไข หรือ 204 เมื่อลบ |

**สิทธิ์และข้อมูล**

- Clinic Admin จัดการแพทย์ภายในคลินิกได้ สร้างโดยส่ง `doctor_code`, `first_name`, `last_name`, `specialty_ids` และ `primary_specialty_id` ที่อยู่ในชุดเดียวกัน ระบบไม่ผูกบัญชีจากอีเมลและไม่รับ `user_id` จากแบบฟอร์ม
- PATCH ส่งเฉพาะข้อมูลที่เปลี่ยน รหัสแพทย์และเลขใบอนุญาตแก้ไขไม่ได้ หากเปลี่ยนความเชี่ยวชาญ ให้ส่งทั้งรายการ ID และ ID หลัก รหัสและเลขใบอนุญาตยังถูกจองไว้หลังลบ
- Doctor ที่มี `doctors.user_id` ตรงกับบัญชีตนเอง แก้ไขชื่อเล่น เบอร์โทร อีเมล รูป ประวัติ ตารางงาน และวันหยุดของตนได้ การผูกบัญชีต้องดำเนินการแยกจาก API นี้
- Staff และแพทย์คนอื่นอ่านตารางได้โดยไม่เห็นเหตุผลการพักหรือประเภทและเหตุผลการลา Patient เห็นเฉพาะโปรไฟล์ที่เปิดใช้งาน โดยซ่อนเบอร์โทร อีเมล เลขใบอนุญาต การผูกบัญชี และตารางภายใน

**เงื่อนไขตารางตรวจ**

- PUT แทนทั้งสัปดาห์ `{"schedules":[]}` ล้างตาราง ใช้วัน 1–7 จันทร์ถึงอาทิตย์ เวลา `HH:mm` ตามเขตเวลาคลินิก และ `slot_duration` เป็นจำนวนนาทีบวก ช่วงที่เปิดใช้งานต้องอยู่ในเวลาเปิดคลินิก ไม่ซ้อนกัน และเวลาพักต้องอยู่ในรอบตรวจของตน
- วันหยุดใช้ `start_at` และ `end_at` แบบ RFC 3339 ไม่นับเวลาสิ้นสุด รองรับ `vacation`, `sick_leave`, `personal_leave`, `training` และ `other` เมื่อใช้ offset ใน query string ให้เข้ารหัสเครื่องหมายบวกเป็น `%2B`
- ระบบตอบ 409 เมื่อข้อมูลซ้ำ ช่วงเวลาซ้อน ตารางตรวจขัดกับเวลาเปิดคลินิกที่แก้ไข หรือการเปลี่ยนตาราง เพิ่มวันหยุด หรือลบแพทย์กระทบนัดหมายที่ยังมีผล สถานะ `cancelled`, `canceled`, `completed` และ `no_show` ไม่นับเป็นเวลาที่ถูกจอง
- การย้อน migration 5 จะลบข้อมูลเพิ่มเติมของแพทย์ ความเชี่ยวชาญ และเวลาพัก ต้องสำรองข้อมูลก่อนและตรวจว่าแพทย์ทุกคนมีบัญชีที่ไม่ซ้ำกันทั่วระบบตามข้อกำหนดเวอร์ชัน 4

### Health check

```http
GET /healthz
```

ตัวอย่างเรียกใช้งาน:

```bash
curl http://localhost:8080/healthz
```

ผลลัพธ์เมื่อเซิร์ฟเวอร์ทำงานปกติ:

```json
{
  "status": "ok"
}
```

## ทดสอบและ build

รันทดสอบทั่วไป

```bash
go test ./...
```

สำหรับการทดสอบ PostgreSQL ให้ตั้ง `$env:TEST_POSTGRES = '1'` ใน PowerShell แล้วรัน `go test -count=1 ./...` การทดสอบคลินิกสร้าง schema แยกใน transaction และ rollback หลังทดสอบ โดยจำลองตัวตนที่ผ่าน Auth0 แล้ว

Build โปรแกรม:

```bash
go build -o medi-queue-backend.exe ./cmd/api
```

## โครงสร้างโปรเจกต์

```text
.
├── cmd/
│   └── api/
│       └── main.go   # จุดเริ่มต้นของ API server
├── api-tests.http    # ตัวอย่าง health-check request
├── go.mod
└── go.sum
```

## หมายเหตุ

- เซิร์ฟเวอร์ใช้พอร์ต `8080` เป็นค่าเริ่มต้น หากพอร์ตนี้ถูกใช้งานอยู่ ให้ตั้ง `PORT=8081` ใน `.env.local` แล้วเริ่มเซิร์ฟเวอร์ใหม่
- `gin.Default()` เปิดใช้งาน Gin Logger และ Recovery middleware
- ค่าจาก environment มีลำดับความสำคัญสูงสุด ตามด้วย `.env.local` และ `.env`
